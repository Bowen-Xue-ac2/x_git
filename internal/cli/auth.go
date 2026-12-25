package cli

import (
	"encoding/json"
	"errors"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	keyring "github.com/zalando/go-keyring"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (a *App) save() error {
	if a.demo {
		return nil
	}
	dir := filepath.Dir(a.cfgFile)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "profile-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	b, e := json.MarshalIndent(a.cfg, "", "  ")
	if e == nil {
		_, e = f.Write(b)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), a.cfgFile)
}
func (a *App) connect() error {
	token := os.Getenv("X_GIT_TOKEN")
	a.user = ""
	if token != "" {
		a.user = "env"
	} else if a.cfg.Active != "" {
		var e error
		service := "x_git"
		if a.cfg.Shared[a.cfg.Active] {
			service = "gh:github.com"
		}
		token, e = keyring.Get(service, a.cfg.Active)
		if e != nil || token == "" {
			a.print("  Sign in again with login\n")
			token = ""
		} else {
			a.user = a.cfg.Active
		}
	}
	a.client = hub.New(token)
	return nil
}
func (a *App) accounts(c, p string) error {
	if c == "auth" || c == "account" && p == "" {
		a.print("  GitHub · %s\n", a.mode())
		for i, u := range a.cfg.Accounts {
			a.print("  %02d  @%s\n", i+1, clean(u))
		}
		return nil
	}
	if a.demo || os.Getenv("X_GIT_TOKEN") != "" {
		return errors.New("exit demo or unset X_GIT_TOKEN to change accounts")
	}
	if len(a.changes) > 0 {
		return errors.New("finish or discard your current draft before changing accounts")
	}
	switch c {
	case "login":
		if !a.TTY || p != "" {
			return errors.New("run login interactively without arguments")
		}
		a.print("  GitHub token (hidden) > ")
		t, e := a.ReadSecret()
		a.print("\n")
		if e != nil || t == "" {
			return errors.New("no token")
		}
		var u struct{ Login string }
		if e = hub.New(t).Get(a.ctx, "/user", &u); e != nil {
			return e
		}
		if u.Login == "" {
			return errors.New("missing GitHub identity")
		}
		if e = keyring.Set("x_git", u.Login, t); e != nil {
			return errors.New("cannot save in OS credential manager")
		}
		a.cfg.Active = u.Login
		delete(a.cfg.Shared, u.Login)
		if !slices.Contains(a.cfg.Accounts, u.Login) {
			a.cfg.Accounts = append(a.cfg.Accounts, u.Login)
		}
	case "account":
		if i, e := strconv.Atoi(p); e == nil && i > 0 && i <= len(a.cfg.Accounts) {
			p = a.cfg.Accounts[i-1]
		}
		if !slices.Contains(a.cfg.Accounts, p) {
			return errors.New("choose an account number or login")
		}
		a.cfg.Active = p
	case "logout":
		if a.cfg.Active == "" {
			return errors.New("no active account")
		}
		if !a.cfg.Shared[a.cfg.Active] {
			if err := keyring.Delete("x_git", a.cfg.Active); err != nil && !errors.Is(err, keyring.ErrNotFound) {
				return err
			}
		}
		delete(a.cfg.Shared, a.cfg.Active)
		a.cfg.Accounts = slices.DeleteFunc(a.cfg.Accounts, func(u string) bool { return u == a.cfg.Active })
		a.cfg.Active = ""
	}
	if err := a.save(); err != nil {
		return err
	}
	a.rows = nil
	a.timeline = timeline{}
	a.here = location{}
	a.localPath = ""
	a.prev = location{}
	a.startPage()
	if err := a.connect(); err != nil {
		return err
	}
	return a.home("")
}
func (a *App) pinTarget(p string) (string, error) {
	repo := a.here.Repo
	if p != "" {
		if r, e := a.pick(p); e == nil && r.Kind == "repo" {
			repo = r.Name
		} else {
			repo = p
		}
	}
	if !validRepo(repo) {
		return "", errors.New("choose a repository by row or OWNER/REPO")
	}
	return repo, nil
}
func (a *App) localFavorite(c, repo string) error {
	if c == "unpin" && !slices.ContainsFunc(a.cfg.Pins[a.user], func(name string) bool { return strings.EqualFold(name, repo) }) {
		return errors.New("no local favorite for this repository")
	}
	pins := slices.DeleteFunc(a.cfg.Pins[a.user], func(s string) bool { return strings.EqualFold(s, repo) })
	if c == "pin" {
		pins = append([]string{repo}, pins...)
	}
	a.cfg.Pins[a.user] = pins
	if err := a.save(); err != nil {
		return err
	}
	a.print("  %s · %s · local favorites only\n", c, repo)
	return nil
}
