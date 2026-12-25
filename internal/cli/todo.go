package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Bowen-Xue-ac2/x_work/desk"
	"github.com/Bowen-Xue-ac2/x_work/todo"
)

func init()                                    { commands = append(commands, "todo") }
func (a *App) todoCommand(args []string) error { return a.runTask(a.ctx, args) }
func (a *App) taskSource(ref string) (string, todo.Origin, error) {
	var item row
	var e error
	if ref == "." {
		item = row{Kind: "repo", Repo: a.repoName(), Name: a.repoName()}
	} else {
		item, e = a.pick(ref)
	}
	if e != nil {
		return "", todo.Origin{}, e
	}
	repo := item.Repo
	if repo == "" && item.Kind == "repo" {
		repo = item.Name
	}
	if repo == "" {
		repo = a.here.Repo
	}
	if !strings.Contains(repo, "/") || strings.ContainsAny(repo, " ?#\\\n") {
		return "", todo.Origin{}, errors.New("choose a GitHub item with a repository")
	}
	title := strings.TrimSpace(item.Name)
	if title == "" {
		title = repo
	}
	target := "https://github.com/" + repo
	id := item.Kind + "/" + item.ID + "/" + item.Path
	if item.Number > 0 {
		kind := "issues"
		if item.Kind == "pr" {
			kind = "pull"
		}
		target += fmt.Sprintf("/%s/%d", kind, item.Number)
		id = fmt.Sprintf("issue/%d", item.Number)
	} else if item.Path != "" && (item.Kind == "file" || item.Kind == "dir") {
		branch := item.Ref
		if branch == "" {
			branch = a.here.Ref
		}
		if branch == "" {
			branch = "HEAD"
		}
		route := "blob"
		if item.Kind == "dir" {
			route = "tree"
		}
		target += "/" + route + "/" + url.PathEscape(branch) + "/" + (&url.URL{Path: strings.TrimPrefix(item.Path, "/")}).EscapedPath()
		id = item.Kind + "/" + branch + "/" + item.Path
	} else if item.ID == "" && item.Path == "" {
		id += title
	}
	return title, todo.Origin{App: "github", Space: repo, Item: id, URL: target}, nil
}

func (a *App) mountTodo() {
	if !a.TTY || !desk.Enabled(a.Out) {
		return
	}
	a.Panel = desk.NewShell(a.demo, a.Color)
	a.Panel.StartAtTop = true
	a.Panel.HasParent = func() bool { return a.repoName() != "" || a.localPath != "" }
	a.Panel.Bookmark = func(line string) func() bool {
		fields := strings.Fields(line)
		if len(fields) == 0 || line == "cd .." || slices.Contains([]string{"pwd", "refresh", "login", "logout", "account", "commit", "push", "add", "discard", "vim", "sync", "mkdir", "rm", "mv", "upload", "touch"}, fields[0]) {
			return nil
		}
		here, prev, local, rows, last, page, user := a.here, a.prev, a.localPath, slices.Clone(a.rows), slices.Clone(a.last), a.page, a.user
		tab, links := a.tab, slices.Clone(a.links)
		t := a.timeline
		t.filters = maps.Clone(t.filters)
		t.events = slices.Clone(t.events)
		return func() bool {
			if a.user != user || len(a.changes) > 0 && (here.Repo != a.here.Repo || here.Ref != a.here.Ref || here.SHA != a.here.SHA || local != a.localPath) {
				return false
			}
			a.here, a.prev, a.localPath, a.rows, a.last, a.page, a.timeline = here, prev, local, rows, last, page, t
			a.tab, a.links = tab, links
			return true
		}
	}
	a.Out = &a.Panel.Capture
	a.Err = &a.Panel.Capture
	a.Panel.Resize = func(w int) { a.width = max(28, w-1) }
	w, _ := desk.Columns(a.width)
	a.width = max(28, w-1)
}
func (a *App) runTask(ctx context.Context, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if a.Panel != nil {
		return a.Panel.Todo(ctx, args, a.taskSource)
	}
	var b *todo.Board
	if a.demo {
		b = todo.Demo()
	} else {
		var err error
		b, err = todo.Open()
		if err != nil {
			return err
		}
	}
	snapshot, e := b.Read()
	if e != nil {
		return e
	}
	changed, e := b.Execute(ctx, snapshot, args, a.taskSource)
	if e != nil {
		return e
	}
	fmt.Fprintln(a.Out, changed.List())
	return nil
}
