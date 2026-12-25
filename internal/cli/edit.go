package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_work/drafts"
	"os"
	"os/exec"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type change struct {
	Old, Data             []byte
	Mode                  string
	Remove, Added, Staged bool
}

func validPath(p string) bool {
	if p == "" || p == "." || p == ".." || path.Clean(p) != p || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../") || strings.ContainsAny(p, "\\:\r\n\x00") || console.Safe(p) != p {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}
func (a *App) editPath(s string) (string, error) {
	if r, e := a.pick(s); e == nil {
		if r.Kind != "file" || r.Repo != a.here.Repo || r.Ref != a.here.SHA {
			return "", errors.New("choose a file from ls in this revision")
		}
		return r.Path, nil
	}
	if s == "" || !validPath(a.abs(s)) {
		return "", errors.New("provide a file path")
	}
	return a.abs(s), nil
}
func (a *App) draft(p string, add bool) (*change, error) {
	if x, ok := a.changes[p]; ok {
		if add || x.Remove {
			return nil, errors.New("path already changed")
		}
		copy := *x
		return &copy, nil
	}
	sha := a.here.Tree
	parts := strings.Split(p, "/")
	for i, name := range parts {
		items, e := a.treeItems(sha, false)
		if e != nil {
			return nil, e
		}
		sha = ""
		for _, it := range items {
			if name != it.Path {
				continue
			}
			if i == len(parts)-1 {
				if add {
					return nil, errors.New("file already exists")
				}
				if it.Type != "blob" || it.Mode != "100644" && it.Mode != "100755" {
					return nil, errors.New("regular files only")
				}
				b, e := a.source(row{ID: it.SHA, Repo: a.here.Repo})
				if e != nil {
					return nil, e
				}
				return &change{Old: b, Data: b, Mode: it.Mode}, nil
			}
			if it.Type != "tree" {
				return nil, errors.New("parent is not a directory")
			}
			sha = it.SHA
			break
		}
		if sha == "" {
			break
		}
	}
	if !add {
		return nil, errors.New("no file · use touch FILE first")
	}
	return &change{Mode: "100644", Added: true}, nil
}
func (a *App) vim(x *change, p string) ([]byte, error) {
	if !a.TTY || !utf8.Valid(x.Data) || strings.ContainsRune(string(x.Data), 0) {
		return nil, errors.New("vim requires an interactive terminal and UTF-8 text")
	}
	args, err := drafts.Vim()
	if err != nil {
		return nil, err
	}
	s, err := drafts.Local()
	if err != nil {
		return nil, err
	}
	d, err := a.snapshot(p, x)
	if err != nil {
		return nil, err
	}
	name, err := s.Begin(d, path.Ext(p), x.Data)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(args[0], append(args[1:], "--", name)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	if err = s.Finish(d); err != nil {
		return nil, fmt.Errorf("draft %s · %w", d.ID, err)
	}
	if runErr != nil {
		return nil, fmt.Errorf("editor stopped · recover %s · %w", d.ID, runErr)
	}
	if string(d.Body) == string(x.Data) {
		_ = s.Drop(d.ID)
	} else {
		a.draftID = d.ID
	}
	return d.Body, nil
}
func (a *App) edit(args []string) error {
	c := strings.ToLower(args[0])
	if err := a.applyEdit(args); err != nil {
		return err
	}
	switch c {
	case "status", "diff", "push":
		return nil
	case "vim":
		if a.draftID != "" {
			a.print("  Local copy · %s · drafts\n", a.draftID)
		}
		return nil
	}
	if len(a.changes) == 0 {
		a.draftID = ""
		return nil
	}
	d, err := a.snapshot("", nil)
	if err == nil {
		var s drafts.Store
		s, err = drafts.Local()
		if err == nil {
			err = s.Save(d)
		}
	}
	if err != nil {
		return fmt.Errorf("draft in memory only · keep this window open · %w", err)
	}
	a.draftID = d.ID
	a.print("  Local copy · %s · drafts\n", d.ID)
	return nil
}
func (a *App) applyEdit(args []string) error {
	if a.here.Repo == "" {
		return errors.New("enter a repository first")
	}
	if a.changes == nil {
		a.changes = map[string]*change{}
	}
	c, s := strings.ToLower(args[0]), arg(args, 1)
	names := []string{}
	for p := range a.changes {
		names = append(names, p)
	}
	sort.Strings(names)
	switch c {
	case "status", "diff":
		a.print("  %s  ·  draft %s  ·  %d files\n", a.path(), a.draftID, len(names))
		for _, p := range names {
			x := a.changes[p]
			state := "modified"
			if x.Added {
				state = "new"
			}
			if x.Remove {
				state = "deleted"
			}
			if x.Staged {
				state += " · staged"
			}
			a.print("  %s  %s\n", p, state)
			if c == "diff" {
				a.delta(x)
			}
		}
		if a.pending != "" {
			a.print("  Message · %s\n", clean(a.pending))
		}
		return nil
	case "commit":
		if s != "-m" || strings.TrimSpace(tail(args, 2)) == "" {
			return errors.New("commit -m MESSAGE")
		}
		if len(names) == 0 {
			return errors.New("nothing to commit")
		}
		for _, p := range names {
			if !a.changes[p].Staged {
				return errors.New("stage or discard all drafts before committing")
			}
		}
		a.pending = tail(args, 2)
		a.print("  Prepared · run diff, then push [NEW-BRANCH] --apply to sign and publish\n")
		return nil
	case "push":
		return a.publish(args[1:], names)
	case "add":
		if s == "." {
			for _, v := range a.changes {
				v.Staged = true
			}
			return nil
		}
	case "upload":
		if len(args) != 3 {
			return errors.New("upload LOCAL REMOTE")
		}
		s = args[2]
	case "mkdir":
		if s == "" {
			return errors.New("mkdir DIR")
		}
		s = path.Join(s, ".gitkeep")
	}
	p, e := a.editPath(s)
	if e != nil {
		return e
	}
	if c == "add" || c == "discard" {
		if a.changes[p] == nil {
			return errors.New("not changed")
		}
		if c == "add" {
			a.changes[p].Staged = true
		} else {
			delete(a.changes, p)
			a.pending = ""
		}
		return nil
	}
	x, e := a.draft(p, c == "touch" || c == "mkdir" || c == "upload")
	if e != nil {
		return e
	}
	switch c {
	case "vim":
		b, e := a.vim(x, p)
		if e != nil {
			return e
		}
		if string(b) == string(x.Data) {
			a.print("  No changes\n")
			return nil
		}
		x.Data = b
	case "upload":
		info, e := os.Stat(args[1])
		if e != nil || !info.Mode().IsRegular() || info.Size() > 10<<20 {
			return errors.New("upload requires a local file up to 10 MiB")
		}
		x.Data, e = os.ReadFile(args[1])
		if e != nil {
			return e
		}
	case "rm", "mv":
		if c == "mv" {
			dst := a.abs(arg(args, 2))
			if len(args) != 3 || !validPath(dst) {
				return errors.New("mv SOURCE DEST")
			}
			y, e := a.draft(dst, true)
			if e != nil {
				return e
			}
			y.Data = x.Data
			y.Mode = x.Mode
			a.changes[dst] = y
		}
		x.Remove = true
		x.Data = nil
	}
	a.pending = ""
	x.Staged = false
	if x.Remove && x.Added {
		delete(a.changes, p)
	} else {
		a.changes[p] = x
	}
	a.print("  Draft · %s · not published\n", p)
	a.delta(x)
	return nil
}
func (a *App) delta(x *change) {
	if !utf8.Valid(x.Data) || !utf8.Valid(x.Old) || len(x.Data)+len(x.Old) > 256<<10 {
		a.print("  %d → %d bytes\n", len(x.Old), len(x.Data))
		return
	}
	old, newer := strings.Split(string(x.Old), "\n"), strings.Split(string(x.Data), "\n")
	for len(old) > 0 && len(newer) > 0 && old[0] == newer[0] {
		old = old[1:]
		newer = newer[1:]
	}
	for len(old) > 0 && len(newer) > 0 && old[len(old)-1] == newer[len(newer)-1] {
		old = old[:len(old)-1]
		newer = newer[:len(newer)-1]
	}
	for _, s := range old {
		a.print("%s\n", a.Paint(console.Coral, "- "+console.Safe(s)))
	}
	for _, s := range newer {
		a.print("%s\n", a.Paint(console.Mint, "+ "+console.Safe(s)))
	}
}
func gitConfig(k string) string {
	b, e := exec.Command("git", "config", "--global", "--get", k).Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func (a *App) publish(args, names []string) error {
	if a.pending == "" || len(names) == 0 {
		return errors.New("prepare a commit first")
	}
	apply := len(args) > 0 && args[len(args)-1] == "--apply"
	if apply {
		args = args[:len(args)-1]
	}
	branch := a.here.Ref
	if len(args) == 1 {
		branch = args[0]
	}
	if len(args) > 1 || exec.Command("git", "check-ref-format", "refs/heads/"+branch).Run() != nil {
		return errors.New("push [NEW-BRANCH] --apply · Git and a valid branch required")
	}
	a.print("  %s → %s @ %s · %d files · GPG + DCO\n", a.mode(), a.here.Repo, clean(branch), len(names))
	if !apply {
		a.print("  Preview only · append --apply to publish\n")
		return nil
	}
	if a.demo || !a.loop || !a.TTY || a.client.Token == "" {
		return errors.New("publishing requires an authenticated interactive session")
	}
	return a.sendCommit(branch, names, gitConfig, signCommit)
}

func signCommit(gpg, key, payload string) ([]byte, error) {
	cmd := exec.Command(gpg, "--armor", "--detach-sign", "--local-user", key, "--output", "-")
	cmd.Stdin = strings.NewReader(payload)
	return cmd.Output()
}

func (a *App) sendCommit(branch string, names []string, configValue func(string) string, sign func(string, string, string) ([]byte, error)) error {
	name, email, key := configValue("user.name"), configValue("user.email"), configValue("user.signingkey")
	if name == "" || email == "" || key == "" || strings.ContainsAny(name+email, "\r\n<>") {
		return errors.New("configure global git user.name, user.email and user.signingkey")
	}
	base := a.baseURL() + "/git"
	var current struct{ Object struct{ SHA string } }
	if branch == a.here.Ref {
		a.client.Clear()
		if e := a.client.Get(a.ctx, base+"/ref/heads/"+escPath(branch), &current); e != nil {
			return e
		}
		if current.Object.SHA != a.here.SHA {
			return errors.New("branch moved · draft retained, push a new branch")
		}
	}
	var tree []map[string]any
	post := func(target string, body any) (string, error) {
		var v struct{ SHA string }
		if e := a.client.Do(a.ctx, "POST", base+target, body, &v); e != nil {
			return "", e
		}
		if v.SHA == "" {
			return "", errors.New("missing Git object ID")
		}
		return v.SHA, nil
	}
	for _, p := range names {
		x := a.changes[p]
		var sha any
		if !x.Remove {
			b, e := post("/blobs", map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(x.Data)})
			if e != nil {
				return e
			}
			sha = b
		}
		tree = append(tree, map[string]any{"type": "blob", "mode": x.Mode, "path": p, "sha": sha})
	}
	root, e := post("/trees", map[string]any{"base_tree": a.here.Tree, "tree": tree})
	if e != nil {
		return e
	}
	now := time.Now().UTC().Truncate(time.Second)
	who := map[string]string{"name": name, "email": email, "date": now.Format(time.RFC3339)}
	msg := strings.TrimSpace(a.pending) + "\n\nSigned-off-by: " + name + " <" + email + ">\n"
	id := fmt.Sprintf("%s <%s> %d +0000", name, email, now.Unix())
	payload := fmt.Sprintf("tree %s\nparent %s\nauthor %s\ncommitter %s\n\n%s", root, a.here.SHA, id, id, msg)
	gpg := configValue("gpg.program")
	if gpg == "" {
		gpg = "gpg"
	}
	sig, e := sign(gpg, key, payload)
	if e != nil {
		return errors.New("GPG signing failed · draft retained")
	}
	var v struct {
		SHA          string
		Verification struct {
			Verified bool
			Reason   string
		}
	}
	e = a.client.Do(a.ctx, "POST", base+"/commits", map[string]any{"message": msg, "parents": []string{a.here.SHA}, "tree": root, "signature": strings.TrimSpace(strings.ReplaceAll(string(sig), "\r\n", "\n")), "author": who, "committer": who}, &v)
	if e != nil {
		return e
	}
	if !v.Verification.Verified || v.SHA == "" {
		return errors.New("GitHub could not verify the commit · branch unchanged")
	}
	var result struct{ Object struct{ SHA string } }
	if branch == a.here.Ref {
		e = a.client.Do(a.ctx, "PATCH", base+"/refs/heads/"+escPath(branch), map[string]any{"sha": v.SHA, "force": false}, &result)
	} else {
		e = a.client.Do(a.ctx, "POST", base+"/refs", map[string]any{"ref": "refs/heads/" + branch, "sha": v.SHA}, &result)
	}
	if e != nil {
		return e
	}
	if result.Object.SHA != v.SHA {
		return errors.New("inspect branch before retrying · unexpected ref")
	}
	a.changes = nil
	a.draftID = ""
	a.pending = ""
	a.here.Ref = branch
	a.here.SHA = v.SHA
	a.here.Tree = root
	a.rows = nil
	a.print("  Verified · %s\n", v.SHA)
	return nil
}
