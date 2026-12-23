package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

func (a *App) resolveLocal(cs []checkout, key string) (checkout, error) {
	if key == "here" {
		key = a.here.Repo
		if key == "" {
			return checkout{}, errors.New("open a GitHub repository first")
		}
	}
	if key == "" {
		key = a.localPath
		if key == "" {
			key = a.here.Repo
		}
	}
	var match *checkout
	if n, err := strconv.Atoi(key); err == nil {
		if n > 0 && n <= len(cs) {
			match = &cs[n-1]
		}
	} else if key != "" {
		for i, c := range cs {
			if pathKey(c.Path) == pathKey(key) || c.matches(key) {
				if match != nil {
					return checkout{}, errors.New("multiple checkouts · use a number from local")
				}
				match = &cs[i]
			}
		}
	}
	if match == nil {
		return checkout{}, errors.New("no mapped checkout · use local or local scan ROOT")
	}
	c, err := probeCheckout(a.ctx, match.Path)
	if err != nil {
		return c, err
	}
	if !slices.Equal(c.Remotes, match.Remotes) {
		return c, errors.New("remotes changed · rescan this checkout first")
	}
	return c, nil
}

func (a *App) local(args []string) error {
	if a.demo || a.cfgFile == "" {
		return errors.New("local Git unavailable in demo")
	}
	op := arg(args, 0)
	if op == "scan" {
		if len(args) != 2 {
			return errors.New("local scan ROOT")
		}
		return a.scanLocal(args[1])
	}
	cs, err := a.checkouts()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return a.listLocal(cs)
	}
	apply := args[len(args)-1] == "--apply"
	if apply {
		if op != "sync" && op != "publish" {
			return errors.New("--apply is for local sync or local publish")
		}
		args = args[:len(args)-1]
	}
	rest := args[1:]
	var key string
	switch op {
	case "bundle", "publish":
		if len(rest) < 1 || len(rest) > 2 {
			return errors.New("use local bundle [N] FILE or local publish [N] NAME")
		}
		if len(rest) == 2 {
			key, rest = rest[0], rest[1:]
		}
	case "gh":
		if len(rest) > 0 {
			if _, e := strconv.Atoi(rest[0]); e == nil || validRepo(rest[0]) {
				key, rest = rest[0], rest[1:]
			}
		}
		if len(rest) > 1 {
			return errors.New("local gh [N] [REMOTE]")
		}
	case "sync", "status":
		if len(rest) > 1 {
			return errors.New("local " + op + " [N]")
		}
		key = arg(rest, 0)
	default:
		if len(rest) != 0 || len(a.changes) > 0 {
			return errors.New("use local N without pending drafts")
		}
		key = op
	}
	c, err := a.resolveLocal(cs, key)
	if err != nil {
		return err
	}
	switch op {
	case "gh":
		for _, r := range c.Remotes {
			if validRepo(key) && len(rest) == 0 && !strings.EqualFold(key, r.Repo) {
				continue
			}
			if r.Repo != "" && (len(rest) == 0 || rest[0] == r.Name) {
				return a.enter(r.Repo, "", "")
			}
		}
		return errors.New("no matching GitHub remote")
	case "bundle":
		return a.localBundle(c, rest[0])
	case "publish":
		return a.publishLocal(c, rest[0], apply, cs)
	case "sync":
		if key == "" && a.localPath == "" {
			key = a.here.Repo
		}
		return a.syncLocal(c, key, apply)
	case "status":
		return a.localStatus(c)
	}
	if err = a.localStatus(c); err != nil {
		return err
	}
	if a.here.Repo != "" {
		a.prev = a.here
	}
	a.here = location{}
	a.localPath = c.Path
	if len(a.rows) > 0 && a.rows[0].Kind != "local" {
		a.rows = nil
	}
	a.last = []string{"local", "status", c.Path}
	return nil
}

type branchState struct {
	Branch, Head, Upstream            string
	Ahead, Behind, Tracked, Untracked int
	Compared                          bool
}

func readBranch(data string) branchState {
	var s branchState
	renameSource := false
	for _, l := range strings.Split(data, "\x00") {
		if renameSource {
			renameSource = false
			continue
		}
		tag, v, _ := strings.Cut(l, " ")
		switch tag {
		case "#":
			k, v, _ := strings.Cut(v, " ")
			switch k {
			case "branch.oid":
				s.Head = v
			case "branch.head":
				s.Branch = v
			case "branch.upstream":
				s.Upstream = v
			case "branch.ab":
				n, e := fmt.Sscanf(v, "+%d -%d", &s.Ahead, &s.Behind)
				s.Compared = n == 2 && e == nil
			}
		case "?":
			s.Untracked++
		case "1", "2", "u":
			s.Tracked++
			renameSource = tag == "2"
		}
	}
	return s
}
func (a *App) branchStatus(c checkout) (branchState, error) {
	data, err := gitAt(a.ctx, c.Path, "status", "--porcelain=v2", "-z", "--branch", "--ahead-behind", "--untracked-files=normal", "--ignore-submodules=none")
	return readBranch(data), err
}
func (a *App) localStatus(c checkout) error {
	s, err := a.branchStatus(c)
	if err != nil {
		return err
	}
	if a.jsonOut {
		return a.json(struct {
			checkout
			branchState
		}{c, s})
	}
	track := "no upstream"
	if s.Upstream != "" {
		track = clean(s.Upstream) + " · missing tracking ref"
		if s.Compared {
			track = fmt.Sprintf("%s · ↑ %d ahead ↓ %d behind (cached)", clean(s.Upstream), s.Ahead, s.Behind)
		}
	}
	a.print("\n  %s  %s\n  %s\n", a.Strong(console.Mint, "◆"), a.Strong(console.Sky, clean(c.Path)), clean(c.label()))
	a.print("  %s  %s · %s\n", a.Strong(console.Iris, clean(s.Branch)), short(s.Head, 10), track)
	a.print("  %d tracked changes · %d untracked entries\n", s.Tracked, s.Untracked)
	return nil
}
