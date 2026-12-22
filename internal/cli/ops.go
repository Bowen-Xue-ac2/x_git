package cli

import (
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"strconv"
	"strings"
	"time"
)

func (a *App) csDetail(r row) error {
	var v struct {
		Name, State, Location string
		Machine               struct {
			Display string `json:"display_name"`
		}
		Git struct {
			Ref         string
			Unpushed    bool `json:"has_unpushed_changes"`
			Uncommitted bool `json:"has_uncommitted_changes"`
		} `json:"git_status"`
	}
	if e := a.client.Get(a.ctx, "/user/codespaces/"+esc(r.Name), &v); e != nil {
		return e
	}
	if a.jsonOut {
		return a.json(v)
	}
	a.print("  %s  %s · %s · %s\n  %s [%s] · uncommitted %t · unpushed %t\n", clean(v.Name), clean(v.State), clean(v.Machine.Display), clean(v.Location), clean(r.Repo), clean(v.Git.Ref), v.Git.Uncommitted, v.Git.Unpushed)
	return nil
}
func (a *App) jobs(r row) error {
	var res struct {
		Jobs []struct {
			Name, Status, Conclusion string
			Steps                    []struct{ Name, Conclusion string }
		}
	}
	if e := a.client.Get(a.ctx, "/repos/"+r.Repo+"/actions/runs/"+r.ID+"/jobs", &res); e != nil {
		return e
	}
	for _, j := range res.Jobs {
		a.print("  %s · %s %s\n", clean(j.Name), clean(j.Status), clean(j.Conclusion))
		for _, s := range j.Steps {
			a.print("    %s   %s\n", clean(s.Conclusion), clean(s.Name))
		}
	}
	return nil
}
func (a *App) runDetail(cmd string, r row, dest string) error {
	target := "/repos/" + r.Repo + "/actions/runs/" + r.ID
	switch cmd {
	case "logs":
		if dest == "" {
			return errors.New("actions logs N NEW.zip")
		}
		b, e := a.client.Archive(a.ctx, target+"/logs")
		if e != nil {
			return e
		}
		return saveNew(dest, b)
	case "watch":
		for i := 0; i < 30; i++ {
			a.client.Clear()
			var x item
			if e := a.client.Get(a.ctx, target, &x); e != nil {
				return e
			}
			a.print("  %s · %s\n", clean(x.Status), clean(x.Conclusion))
			if x.Status == "completed" {
				return a.jobs(r)
			}
			select {
			case <-a.ctx.Done():
				return a.ctx.Err()
			case <-time.After(5 * time.Second):
			}
		}
		return errors.New("watch paused after 150 seconds")
	}
	return errors.New("actions [watch N|logs N DEST.zip|rerun N]")
}
func (a *App) assets(r row) error {
	var res item
	if e := a.client.Get(a.ctx, "/repos/"+r.Repo+"/releases/"+r.ID, &res); e != nil {
		return e
	}
	a.printHint(res.Tag + "  " + res.Name)
	if !a.jsonOut {
		a.print("%s\n", console.Safe(res.Body))
	}
	var rows []row
	for _, x := range res.Assets {
		rows = append(rows, row{Kind: "asset", Repo: r.Repo, Name: x.Name, Info: fmt.Sprintf("%d B", x.Size), ID: fmt.Sprint(x.ID)})
	}
	return a.show("Release assets · download N NEWFILE", rows)
}
func isWrite(c, p string) bool {
	switch c {
	case "star", "unstar", "read", "done", "mute", "reply", "close", "reopen", "approve", "merge", "comment", "changes", "assign", "label":
		return true
	case "issue", "pr", "release":
		return p == "new"
	case "actions":
		return p == "rerun"
	case "cs":
		return p == "start" || p == "stop" || p == "new" || p == "delete"
	}
	return false
}
func (a *App) write(args []string) error {
	apply := args[len(args)-1] == "--apply"
	if apply {
		args = args[:len(args)-1]
	}
	c, p, s := strings.ToLower(args[0]), arg(args, 1), arg(args, 2)
	method, target, label := "POST", "", ""
	var body any
	repo := a.here.Repo
	switch c {
	case "repo":
		if p == "new" {
			if !validRepo("owner/"+s) || strings.Contains(s, "/") {
				return errors.New("repo new NAME [public]")
			}
			public := arg(args, 3) == "public"
			label = "private " + s
			if public {
				label = "PUBLIC " + s
			}
			target = "/user/repos"
			body = map[string]any{"name": s, "private": !public, "auto_init": true}
		} else {
			if !validRepo(s) {
				return errors.New("repo fork OWNER/REPO")
			}
			target = "/repos/" + s + "/forks"
		}
	case "star", "unstar":
		if p != "" {
			r, e := a.selected("repo", p)
			if e != nil {
				return e
			}
			repo = r.Name
		}
		if !validRepo(repo) {
			return errors.New("select a repo")
		}
		method = "PUT"
		if c == "unstar" {
			method = "DELETE"
		}
		target = "/user/starred/" + repo
	case "read", "done", "mute":
		r, e := a.selected("notice", p)
		if e != nil {
			return e
		}
		label = r.Name
		target = "/notifications/threads/" + esc(r.ID)
		switch c {
		case "read":
			method = "PATCH"
		case "done":
			method = "DELETE"
		case "mute":
			method = "PUT"
			target += "/subscription"
			body = map[string]bool{"ignored": true}
		}
	case "release":
		if repo == "" || s == "" || tail(args, 3) == "" {
			return errors.New("release new TAG TITLE")
		}
		target = a.baseURL() + "/releases"
		label = s + " · " + tail(args, 3)
		body = map[string]any{"tag_name": s, "name": tail(args, 3), "target_commitish": a.here.SHA, "draft": true}
	case "reply", "close", "reopen", "approve", "merge", "comment", "changes", "assign", "label":
		r, e := a.pick(p)
		if e != nil || !validRepo(r.Repo) || r.Number <= 0 || !(r.Kind == "pr" || r.Kind == "issue" || r.Kind == "notice" && (r.Path == "Issue" || r.Path == "PullRequest")) {
			return errors.New("select an issue or PR by list number")
		}
		label = r.Name
		target = object(r)
		switch c {
		case "assign", "label":
			if s == "" {
				return errors.New("provide a user or label")
			}
			if c == "assign" {
				target += "/assignees"
				body = map[string]any{"assignees": []string{strings.TrimPrefix(s, "@")}}
			} else {
				target += "/labels"
				body = map[string]any{"labels": []string{tail(args, 2)}}
			}
		case "reply":
			if strings.TrimSpace(tail(args, 2)) == "" {
				return errors.New("reply N TEXT")
			}
			body = map[string]string{"body": tail(args, 2)}
			target += "/comments"
		case "close", "reopen":
			method = "PATCH"
			state := "closed"
			if c == "reopen" {
				state = "open"
			}
			body = map[string]string{"state": state}
		case "approve", "merge", "changes", "comment":
			if r.Kind != "pr" && r.Path != "PullRequest" {
				return errors.New("select a pull request")
			}
			if s == "" {
				return errors.New("supply reviewed head SHA after list number · see open N")
			}
			if c == "comment" {
				line, err := strconv.Atoi(arg(args, 4))
				if err != nil || line < 1 || !validPath(arg(args, 3)) || tail(args, 5) == "" {
					return errors.New("comment N SHA FILE LINE TEXT")
				}
				target = pull(r) + "/comments"
				body = map[string]any{"body": tail(args, 5), "commit_id": s, "path": args[3], "line": line, "side": "RIGHT"}
			} else if c == "changes" {
				if tail(args, 3) == "" {
					return errors.New("changes N SHA TEXT")
				}
				target = pull(r) + "/reviews"
				body = map[string]string{"event": "REQUEST_CHANGES", "body": tail(args, 3), "commit_id": s}
			} else if c == "approve" {
				target = pull(r) + "/reviews"
				body = map[string]string{"event": "APPROVE", "commit_id": s}
			} else {
				method = "PUT"
				target = pull(r) + "/merge"
				body = map[string]string{"sha": s}
			}
		}
	case "issue", "pr":
		if repo == "" || s == "" {
			return errors.New("in a repo use issue new TITLE or pr new BASE TITLE")
		}
		if c == "issue" {
			target = a.baseURL() + "/issues"
			body = map[string]string{"title": tail(args, 2)}
		} else {
			if tail(args, 3) == "" || s == a.here.Ref {
				return errors.New("pr new BASE TITLE from a different branch")
			}
			target = a.baseURL() + "/pulls"
			body = map[string]string{"title": tail(args, 3), "base": s, "head": a.here.Ref}
			label = a.here.Ref + " → " + s
		}
	case "actions":
		r, e := a.selected("run", s)
		if e != nil {
			return e
		}
		label = r.Name + " · may consume Actions minutes"
		target = "/repos/" + r.Repo + "/actions/runs/" + r.ID + "/rerun"
	case "cs":
		label = "compute or storage charges may apply"
		if p == "new" {
			if repo == "" {
				return errors.New("enter a repo first")
			}
			target = a.baseURL() + "/codespaces"
			body = map[string]string{"ref": a.here.Ref}
		} else {
			r, e := a.selected("cs", s)
			if e != nil {
				return e
			}
			target = "/user/codespaces/" + esc(r.Name)
			if p == "delete" {
				if arg(args, 3) != r.Name {
					return errors.New("deletion can lose unsaved work · cs delete N EXACT-NAME --apply")
				}
				method = "DELETE"
			} else {
				target += "/" + p
			}
		}
	}
	if target == "" {
		return errors.New("missing operation")
	}
	a.print("  %s · %s %s  %s\n", a.mode(), method, clean(target), clean(label))
	if !apply {
		a.print("  Preview only · append --apply to submit\n")
		return nil
	}
	var reply struct {
		URL    string `json:"html_url"`
		Name   string
		Merged bool
	}
	var out any
	if c == "merge" || c == "issue" || c == "pr" || c == "reply" || c == "repo" || c == "release" || c == "cs" && p == "new" {
		out = &reply
	}
	if e := a.client.Do(a.ctx, method, target, body, out); e != nil {
		return e
	}
	if c == "merge" && !reply.Merged {
		return errors.New("not merged · check branch protection and checks")
	}
	a.print("  Submitted  %s\n", clean(reply.URL+reply.Name))
	a.rows = nil
	return nil
}
