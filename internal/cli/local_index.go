package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

// Keep machine-specific paths and public identifiers out of account settings.
// Never persist the URL (which may contain credentials).
type checkout struct {
	Path    string
	Remotes []localRemote
}
type localRemote struct{ Name, Repo string }

func githubSlug(raw string) string {
	var name string
	if strings.HasPrefix(strings.ToLower(raw), "git@github.com:") {
		name = raw[len("git@github.com:"):]
	} else {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "ssh" && u.Scheme != "git" && u.Scheme != "http") ||
			!strings.EqualFold(u.Hostname(), "github.com") || u.RawQuery != "" || u.Fragment != "" {
			return ""
		}
		name = strings.TrimPrefix(u.EscapedPath(), "/")
	}
	name = strings.TrimSuffix(strings.TrimSuffix(name, "/"), ".git")
	if !validRepo(name) {
		return ""
	}
	return name
}

// Git errors may echo URLs. Only return operation names and exit status.
func gitAt(ctx context.Context, dir string, args ...string) (string, error) {
	base := []string{"--no-pager", "--no-optional-locks", "-c", "core.fsmonitor=false", "-C", dir}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_TERMINAL_PROMPT", "X_GIT_TOKEN":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed (%w)", args[0], err)
	}
	return strings.TrimSuffix(string(b), "\n"), nil
}

func probeCheckout(ctx context.Context, dir string) (checkout, error) {
	c := checkout{Path: dir}
	marker, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil || (!marker.IsDir() && !marker.Mode().IsRegular()) {
		return c, errors.New("missing checkout · run local scan ROOT")
	}
	data, err := gitAt(ctx, dir, "remote", "-v")
	if err != nil {
		return c, err
	}
	for _, line := range strings.Split(data, "\n") {
		name, raw, ok := strings.Cut(line, "\t")
		raw, _, fetch := strings.Cut(raw, " (fetch)")
		if !ok || !fetch {
			continue
		}
		r := localRemote{name, githubSlug(raw)}
		if name == "origin" {
			c.Remotes = append([]localRemote{r}, c.Remotes...)
		} else {
			c.Remotes = append(c.Remotes, r)
		}
	}
	return c, nil
}

func (c checkout) matches(repo string) bool {
	for _, r := range c.Remotes {
		if r.Repo != "" && strings.EqualFold(r.Repo, repo) {
			return true
		}
	}
	return false
}
func (c checkout) label() string {
	if len(c.Remotes) == 0 {
		return "local only"
	}
	var labels []string
	for _, r := range c.Remotes {
		slug := r.Repo
		if slug == "" {
			slug = "other Git"
		}
		labels = append(labels, r.Name+" → "+slug)
	}
	return strings.Join(labels, " · ")
}
func (a *App) indexPath() string { return filepath.Join(filepath.Dir(a.cfgFile), "local-repos.json") }
func (a *App) checkouts() ([]checkout, error) {
	if a.demo || a.cfgFile == "" {
		return nil, nil
	}
	data, err := os.ReadFile(a.indexPath())
	if os.IsNotExist(err) {
		return []checkout{}, nil
	}
	if err != nil {
		return nil, err
	}
	cs := []checkout{}
	if err = json.Unmarshal(data, &cs); err != nil {
		return nil, errors.New("invalid local-repos.json")
	}
	return cs, nil
}
func (a *App) saveCheckouts(cs []checkout) error {
	dir := filepath.Dir(a.cfgFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "repos-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cs)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), a.indexPath())
}

func pathKey(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// Keep row numbers stable across scans, including when a drive is offline.
func (a *App) scanLocal(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if info, e := os.Lstat(root); e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("choose a real directory")
	}
	cs, err := a.checkouts()
	if err != nil {
		return err
	}
	ids := map[string]int{}
	for i, c := range cs {
		ids[pathKey(c.Path)] = i
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != root {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			switch strings.ToLower(d.Name()) {
			case "vendor", "build", "dist", "node_modules", "__pycache__", "venv":
				return filepath.SkipDir
			}
		}
		if _, e := os.Lstat(filepath.Join(p, ".git")); e == nil {
			c, e := probeCheckout(a.ctx, p)
			if e != nil {
				return fmt.Errorf("%s: %w", clean(p), e)
			}
			if i, ok := ids[pathKey(p)]; ok {
				cs[i] = c
			} else {
				cs = append(cs, c)
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		if p != root && filepath.Dir(p) != root {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = a.saveCheckouts(cs); err != nil {
		return err
	}
	return a.listLocal(cs)
}

func (a *App) listLocal(cs []checkout) error {
	a.last = []string{"local"}
	a.rows = nil
	if a.jsonOut {
		return a.json(cs)
	}
	a.print("\n  %s  %s\n", a.Strong(console.Mint, "◆"), a.Strong(console.Iris, "Local Git · select N, then local status or local gh"))
	for i, c := range cs {
		a.rows = append(a.rows, row{Kind: "local", Name: c.Path, Path: c.Path, Info: c.label()})
		a.print("  %s  %s\n      %s\n", a.Paint(console.Steel, fmt.Sprintf("%02d", i+1)), a.Strong(console.Sky, clean(c.Path)), a.Paint(console.Soft, clean(c.label())))
	}
	if len(cs) == 0 {
		a.printHint("Register trusted checkouts with local scan ROOT")
	}
	return nil
}
