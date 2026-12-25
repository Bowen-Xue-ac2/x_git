package cli

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Bowen-Xue-ac2/x_work/drafts"
)

type gitDraft struct {
	Repo, Ref, SHA, Path, Pending string
	Changes                       map[string]*change
}

func (a *App) draftAccount() string {
	if a.demo {
		return "demo"
	}
	if a.user == "env" && a.client != nil {
		return fmt.Sprintf("env-%x", sha256.Sum256([]byte(a.client.Token)))
	}
	if a.user == "" {
		return "public"
	}
	return strings.ToLower(a.user)
}

func (a *App) snapshot(p string, x *change) (*drafts.Entry, error) {
	label := a.here.Repo + " [" + a.here.Ref + "]"
	state := gitDraft{a.here.Repo, a.here.Ref, a.here.SHA, p, a.pending, map[string]*change{}}
	for n, v := range a.changes {
		state.Changes[n] = v
	}
	if p != "" {
		label += " " + p
		copy := *x
		copy.Data = nil
		copy.Staged = false
		state.Changes[p] = &copy
		state.Pending = ""
	}
	d := drafts.New("git", a.draftAccount(), a.here.Repo, label)
	b, err := json.Marshal(state)
	if p == "" {
		d.Body = b
	} else {
		d.Extra = b
		d.Body = x.Data
		d.Base = x.Data
	}
	return d, err
}

func (a *App) recoverChanges(args []string) error {
	s, err := drafts.Local()
	if err != nil {
		return err
	}
	account := a.draftAccount()
	if strings.EqualFold(args[0], "drafts") {
		return s.Run(a.Out, "git", account, args[1:])
	}
	if len(args) != 2 {
		return errors.New("recover ID · see drafts")
	}
	if len(a.changes) > 0 || a.pending != "" {
		return errors.New("active draft · open a separate session to recover")
	}
	d, err := s.Load(args[1])
	if err != nil {
		return err
	}
	if d.Account != account || d.App != "git" {
		return errors.New("different client or GitHub account")
	}
	var state gitDraft
	data := d.Extra
	if len(data) == 0 || string(data) == "null" {
		data = d.Body
	}
	if json.Unmarshal(data, &state) != nil || len(state.Changes) == 0 {
		return errors.New("invalid repository draft")
	}
	if state.Repo == "" || state.Repo != a.here.Repo || state.Ref != a.here.Ref || state.SHA != a.here.SHA {
		return fmt.Errorf("open %s [%s] at the original revision · no overwrite · drafts export %s FILE", clean(state.Repo), clean(state.Ref), d.ID)
	}
	for p, v := range state.Changes {
		if !validPath(p) || v == nil {
			return errors.New("invalid file in saved edit")
		}
	}
	if state.Path != "" {
		v := state.Changes[state.Path]
		if v == nil {
			return errors.New("missing draft path")
		}
		v.Data = d.Body
	}
	a.changes = state.Changes
	a.pending = state.Pending
	a.draftID = d.ID
	return a.applyEdit([]string{"status"})
}
