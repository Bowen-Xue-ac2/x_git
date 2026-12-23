package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var profileLogin = regexp.MustCompile("^[A-Za-z0-9_-]+$")

// A separate, account-specific file lets successive CLI invocations share a plan
// without rewriting account or credential settings.
func (a *App) planPath(login string) string {
	return filepath.Join(filepath.Dir(a.cfgFile), "profile-pins-"+strings.ToLower(login)+".json")
}
func (a *App) loadPins(current pinPlan) (pinPlan, error) {
	if a.demo {
		if a.demoPins == nil {
			return current, nil
		}
		return *a.demoPins, nil
	}
	data, err := os.ReadFile(a.planPath(current.Login))
	if errors.Is(err, os.ErrNotExist) {
		return current, nil
	}
	if err != nil {
		return pinPlan{}, err
	}
	var p pinPlan
	if json.Unmarshal(data, &p) != nil || p.Login != current.Login || len(p.After) > 6 || p.Before == nil || p.After == nil {
		return pinPlan{}, errors.New("invalid pin plan · use sync --discard")
	}
	for i, it := range p.After {
		if !validRepo(it.Name) || it.ID <= 0 || pinIndex(p.After, it.Name) != i {
			return pinPlan{}, errors.New("invalid pin entry · use sync --discard")
		}
	}
	return p, nil
}
func (a *App) storePins(p pinPlan) error {
	if a.demo {
		a.demoPins = &p
		return nil
	}
	file := a.planPath(p.Login)
	if slices.Equal(p.Before, p.After) {
		err := os.Remove(file)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), "pins-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if p.Before == nil {
		p.Before = []profilePin{}
	}
	if p.After == nil {
		p.After = []profilePin{}
	}
	err = json.NewEncoder(f).Encode(p)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

func (a *App) publicRepo(repo string) (profilePin, error) {
	if a.demo {
		return profilePin{repo, 2}, nil
	}
	var v struct {
		ID         int64
		FullName   string `json:"full_name"`
		Visibility string
	}
	if err := a.client.Get(a.ctx, "/repos/"+repo, &v); err != nil {
		return profilePin{}, err
	}
	if !strings.EqualFold(v.FullName, repo) || v.Visibility != "public" || v.ID <= 0 {
		return profilePin{}, errors.New("select a public GitHub repository")
	}
	return profilePin{v.FullName, v.ID}, nil
}

func (a *App) pins(c string, args []string) error {
	flag := ""
	if len(args) > 0 && strings.HasPrefix(args[len(args)-1], "--") {
		flag = args[len(args)-1]
		args = args[:len(args)-1]
	}
	var target string
	if c == "sync" {
		if len(args) > 0 || !slices.Contains([]string{"", "--discard", "--check", "--apply"}, flag) {
			return errors.New("sync [--check|--apply|--discard]")
		}
	} else {
		if len(args) > 1 || !slices.Contains([]string{"", "--local", "--apply"}, flag) {
			return errors.New("pin or unpin [N|OWNER/REPO] [--local|--apply]")
		}
		var err error
		target, err = a.pinTarget(arg(args, 0))
		if err != nil {
			return err
		}
		if flag == "--local" {
			return a.localFavorite(c, target)
		}
	}
	current, err := a.readPins()
	if err != nil {
		return err
	}
	if !profileLogin.MatchString(current.Login) {
		return errors.New("unexpected GitHub login")
	}
	if a.demo && (flag == "--apply" || flag == "--check") {
		return errors.New("offline demo · browser disabled")
	}
	if flag == "--discard" {
		if err := a.storePins(current); err != nil {
			return err
		}
		a.print("  Cleared pending profile edits for @%s\n", current.Login)
	}
	if flag == "--check" {
		if err := a.runPinBrowser(current, false); err != nil {
			return err
		}
		a.print("  Browser confirmed @%s and %d current pins · no changes made\n", current.Login, len(current.Before))
		return nil
	}
	p, err := a.loadPins(current)
	if err != nil {
		return err
	}
	if !slices.Equal(p.Before, current.Before) {
		if slices.Equal(p.After, current.Before) {
			if err = a.storePins(current); err != nil {
				return err
			}
			p = current
		} else {
			a.print("  GitHub changed since staging. Current profile follows.\n")
			a.showPinPlan(current)
			return errors.New("sync stopped · use sync --discard to reload, then stage again")
		}
	}
	if c != "sync" {
		if flag == "--apply" && !slices.Equal(p.Before, p.After) {
			return errors.New("pending changes · review with sync, then sync --apply or sync --discard")
		}
		var x profilePin
		if i := pinIndex(p.After, target); i >= 0 {
			x = p.After[i]
		} else if i := pinIndex(p.Before, target); i >= 0 {
			x = p.Before[i]
		} else if c == "pin" {
			x, err = a.publicRepo(target)
			if err != nil {
				return err
			}
		} else {
			return errors.New("not in GitHub pins · for a local favorite use unpin OWNER/REPO --local")
		}
		p, err = p.change(x, c == "pin")
		if err != nil {
			return err
		}
		if err = a.storePins(p); err != nil {
			return err
		}
	}
	if a.jsonOut && flag != "--apply" {
		return a.json(p)
	}
	// Keep the original row numbers stable across consecutive pin/unpin
	// commands. Only sync or a verified write replaces the active list.
	if c == "sync" {
		a.pinRows(p.After)
		a.showPinPlan(p)
	} else {
		a.print("  @%s · %s %s\n", p.Login, c, clean(target))
	}
	if slices.Equal(p.Before, p.After) {
		a.print("  GitHub up to date · no pending changes\n")
		return nil
	}
	if flag != "--apply" {
		a.print("  Pending · sync previews · sync --apply saves to GitHub · sync --discard cancels\n")
		return nil
	}
	for _, item := range p.After {
		if pinIndex(p.Before, item.Name) >= 0 {
			continue
		}
		fresh, err := a.publicRepo(item.Name)
		if err != nil {
			return err
		}
		if item != fresh {
			return errors.New("repository changed · sync --discard and select again")
		}
	}
	if err := a.runPinBrowser(p, true); err != nil {
		return err
	}
	// Only an independent API read can confirm a web write. Never resend it here.
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-a.ctx.Done():
				return a.ctx.Err()
			case <-time.After(time.Second):
			}
		}
		actual, e := a.readPins()
		if e == nil && actual.Login == p.Login && slices.Equal(actual.Before, p.After) {
			if err = a.storePins(actual); err != nil {
				return fmt.Errorf("GitHub verified, local cleanup failed: %w", err)
			}
			a.pinRows(actual.Before)
			a.showPinPlan(actual)
			a.print("  Verified on GitHub · https://github.com/%s\n", p.Login)
			return nil
		}
	}
	return errors.New("save unconfirmed · check GitHub and run sync before retrying")
}
func (a *App) pinRows(items []profilePin) {
	a.rows = nil
	for _, it := range items {
		a.rows = append(a.rows, row{Kind: "repo", Name: it.Name})
	}
	a.last = []string{"sync"}
}
