package cli

import (
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"net/url"
	"strconv"
	"strings"
)

type item struct {
	ID                                                                                                                       any
	Login, Name, Path, SHA, Description, Language, Title, Body, State, Conclusion, Reason, HTMLURL, Message, Patch, Filename string
	Status                                                                                                                   any    // A string for workflow runs, an object or null on issues.
	FullName                                                                                                                 string `json:"full_name"`
	URL                                                                                                                      string `json:"html_url"`
	RepoURL                                                                                                                  string `json:"repository_url"`
	Display                                                                                                                  string `json:"display_title"`
	Tag                                                                                                                      string `json:"tag_name"`
	Number                                                                                                                   int
	Private, Unread                                                                                                          bool
	User                                                                                                                     struct{ Login string }
	Repository                                                                                                               struct {
		FullName string `json:"full_name"`
	}
	Subject struct{ Title, Type, URL string }
	Commit  struct{ Message string }
	Head    struct{ SHA string }
	Pull    *struct{} `json:"pull_request"`
	Files   []struct{ Filename, Patch string }
	Assets  []struct {
		Name string
		Size int
		ID   int64
	}
}

func idOf(id any) string {
	if f, ok := id.(float64); ok {
		return strconv.FormatInt(int64(f), 10)
	}
	return fmt.Sprint(id)
}
func page(query string, n int) string {
	join := "?"
	if strings.Contains(query, "?") {
		join = "&"
	}
	return query + join + "per_page=30&page=" + strconv.Itoa(n)
}
func (a *App) browse(c string, args []string) error {
	p, s := arg(args, 1), arg(args, 2)
	repo := a.here.Repo
	base := a.baseURL()
	kind, target, title := "", "", c
	var tab repoTab
	var list []item
	var box struct {
		Items, Codespaces, Commits []item
		Runs                       []item `json:"workflow_runs"`
		Incomplete                 bool   `json:"incomplete_results"`
	}
	search := func(k, typ, q string) {
		kind = k
		title = "Search · " + q
		target = "/search/" + typ + "?q=" + url.QueryEscape(q)
	}
	switch c {
	case "repo":
		kind = "repo"
		target = "/user/repos?sort=updated"
		switch p {
		case "org":
			if s == "" {
				return errors.New("repo org NAME")
			}
			target = "/orgs/" + esc(s) + "/repos?sort=updated"
		case "private", "public":
			target += "&visibility=" + p
		case "owned":
			target += "&affiliation=owner"
		case "all", "":
		default:
			target = "/users/" + esc(strings.TrimPrefix(p, "@")) + "/repos?sort=updated"
		}
	case "stars":
		kind = "repo"
		target = "/user/starred"
	case "search", "/", "grep":
		typ := "repo"
		q := tail(args, 1)
		types := map[string]string{"repo": "repositories", "user": "users", "pr": "issues", "issue": "issues", "code": "code", "commit": "commits"}
		if c == "grep" {
			if repo == "" || q == "" {
				return errors.New("enter a repository and use grep TEXT")
			}
			typ = "code"
			q += " repo:" + repo
		} else if _, ok := types[p]; ok {
			typ = p
			q = tail(args, 2)
		}
		if q == "" {
			return errors.New("search [repo|code|user|pr|issue|commit] QUERY")
		}
		if typ == "pr" || typ == "issue" {
			q += " is:" + typ
		}
		if typ == "code" {
			kind = "file"
			a.printHint("Code search · default branch index")
		}
		search(typ, types[typ], q)
		if typ == "code" {
			kind = "file"
		}
	case "assigned":
		search("issue", "issues", "is:open assignee:@me")
	case "review":
		search("pr", "issues", "is:open is:pr review-requested:@me")
	case "inbox", "unread", "mentions":
		kind = "notice"
		target = "/notifications"
		switch p {
		case "all":
			target += "?all=true"
		case "done":
			target += "?all=true&is_done=true"
		default:
			title = "Unread · Inbox"
		}
	case "issue", "pr":
		if p != "" && p != "list" && p != "global" && p != "open" && p != "closed" && p != "all" && !validRepo(p) {
			if p == "diff" || p == "checks" {
				p, s = s, p
			}
			r, e := a.numbered(c, p)
			if e != nil {
				return e
			}
			if s == "diff" {
				return a.prDiff(r)
			}
			if s == "checks" {
				return a.checks(r)
			}
			return a.thread(r)
		}
		scope, state, err := a.discussionScope(p, s)
		if err != nil {
			return err
		}
		repo = scope
		if repo == "" {
			scope = "global"
		}
		args = []string{c, scope, state}
		if repo != "" && c == "pr" {
			kind = c
			target = "/repos/" + repo + "/pulls?state=" + state
		} else {
			// /repos/.../issues also returns PRs. Filter on GitHub before pagination.
			query := "is:" + c
			if state != "all" {
				query = "is:" + state + " " + query
			}
			if repo == "" {
				query += " involves:@me"
			} else {
				query += " repo:" + repo + " sort:created-desc"
			}
			search(c, "issues", query)
		}
		if repo != "" {
			tab = repoTab{repo: repo, kind: c}
			title = repo + " · " + map[string]string{"pr": "Pull requests", "issue": "Issues"}[c] + " · " + state
		}
	case "cs":
		kind = "cs"
		target = "/user/codespaces"
		title = "Codespaces"
		if p == "status" {
			r, e := a.selected("cs", s)
			if e != nil {
				return e
			}
			return a.csDetail(r)
		}
		if p != "" && p != "list" {
			return errors.New("cs list | status N | ssh N | new | start N | stop N | delete N")
		}
	case "branch", "actions", "release", "history", "log", "diff":
		if repo == "" {
			return errors.New("enter a repository first")
		}
		switch c {
		case "branch":
			kind = "branch"
			target = base + "/branches"
		case "actions":
			kind = "run"
			target = base + "/actions/runs"
			if p != "" {
				r, e := a.selected(kind, s)
				if e != nil {
					return e
				}
				return a.runDetail(p, r, arg(args, 3))
			}
		case "release":
			kind = "release"
			target = base + "/releases"
			if p == "latest" {
				var x item
				if e := a.client.Get(a.ctx, target+"/latest", &x); e != nil {
					return e
				}
				return a.assets(row{Repo: repo, ID: idOf(x.ID)})
			}
			if p == "assets" {
				r, e := a.selected(kind, s)
				if e != nil {
					return e
				}
				return a.assets(r)
			}
		case "log", "history":
			kind = "commit"
			target = base + "/commits?sha=" + esc(a.here.SHA)
			if p != "" {
				r, e := a.resolveFile(p)
				if e != nil {
					return e
				}
				if r.Repo != repo {
					return errors.New("open the target repository first")
				}
				target += "&path=" + url.QueryEscape(r.Path)
				args = []string{c, "/" + r.Path}
			}
		case "diff":
			if !strings.Contains(p, "...") {
				return errors.New("diff BASE...HEAD")
			}
			var v item
			if e := a.client.Get(a.ctx, base+"/compare/"+esc(p), &v); e != nil {
				return e
			}
			a.patches(v)
			return nil
		}
	}
	if target == "" {
		return errors.New("missing target")
	}
	if a.client.Token == "" && (strings.HasPrefix(target, "/user/") || kind == "notice") {
		return errors.New("login required · for public repos use repo USER or search")
	}
	dest := any(&list)
	boxed := strings.HasPrefix(target, "/search/") || kind == "run" || kind == "cs"
	if boxed {
		dest = &box
	}
	if e := a.client.Get(a.ctx, page(target, a.page), dest); e != nil {
		if kind == "notice" {
			return fmt.Errorf("%w · Inbox requires notifications or repo scope on a compatible token", e)
		}
		return e
	}
	if boxed {
		switch kind {
		case "cs":
			list = box.Codespaces
		case "run":
			list = box.Runs
		default:
			list = box.Items
		}
		if box.Incomplete {
			a.printHint("GitHub returned partial results")
		}
	}
	var rows []row
	var mapped []checkout
	if kind == "repo" {
		mapped, _ = a.checkouts()
	}
	for _, x := range list {
		r := row{Kind: kind, Name: x.Name, Repo: repo, ID: idOf(x.ID), Number: x.Number}
		if validRepo(x.Repository.FullName) {
			r.Repo = x.Repository.FullName
		}
		if name := strings.TrimPrefix(x.RepoURL, "https://api.github.com/repos/"); validRepo(name) {
			r.Repo = name
		}
		switch kind {
		case "repo":
			r.Name = x.FullName
			r.Info = x.Language + "  " + x.Description
			if x.Private {
				r.Info = "private · " + r.Info
			}
			for _, c := range mapped {
				if c.matches(r.Name) {
					r.Info = "local · " + r.Info
					break
				}
			}
		case "user":
			r.Name = x.Login
		case "file":
			r.Path = x.Path
			r.Name = r.Repo + "/" + x.Path
			r.ID = x.SHA
		case "notice":
			if c == "mentions" && x.Reason != "mention" && x.Reason != "team_mention" {
				continue
			}
			r.Name = x.Subject.Title
			r.Info = r.Repo + " · " + x.Reason
			if x.Unread {
				r.Name = "● " + r.Name
			}
			r.Path = x.Subject.Type
			r.Number, _ = strconv.Atoi(x.Subject.URL[strings.LastIndex(x.Subject.URL, "/")+1:])
		case "pr", "issue":
			if x.Pull != nil {
				r.Kind = "pr"
			}
			if c == "issue" && r.Kind == "pr" {
				continue
			}
			r.Name = fmt.Sprintf("#%d %s", x.Number, x.Title)
			r.Info = r.Repo + " @" + x.User.Login
		case "commit":
			r.ID = x.SHA
			r.Name = short(x.SHA, 9) + "  " + strings.Split(x.Commit.Message, "\n")[0]
			r.Info = r.Repo
		case "release":
			r.Name = x.Tag + "  " + x.Name
		case "run":
			status, _ := x.Status.(string)
			r.Info = status + " " + x.Conclusion
			r.Name = x.Name + " · " + x.Display
		case "cs":
			r.Info = x.State + " · " + r.Repo
		}
		rows = append(rows, r)
	}
	a.startPage(args...)
	if tab.repo != "" {
		a.focus(tab)
		a.repoNav()
	} else if kind == "pr" || kind == "issue" || kind == "notice" {
		a.printHint("open N · repo N opens its repository")
	}
	if c == "cs" && a.TTY && len(rows) > 0 {
		a.printHint("cs ssh N --apply  ·  stops on exit only if started here")
	}
	if len(list) == 30 && len(rows) < 30 {
		a.printHint("Filtered page · use next to continue")
	}
	return a.show(title, rows)
}
func (a *App) printHint(msg string) {
	if !a.jsonOut {
		a.print("  %s\n", a.Paint(console.Steel, clean(msg)))
	}
}
func (a *App) selected(kind, s string) (row, error) {
	r, e := a.pick(s)
	if e != nil || r.Kind != kind {
		return row{}, fmt.Errorf("select a %s from the current list", kind)
	}
	return r, nil
}
func (a *App) numbered(kind, s string) (row, error) {
	n, e := strconv.Atoi(strings.TrimPrefix(s, "#"))
	if e != nil || n < 1 {
		return row{}, errors.New("use a positive number")
	}
	repo := a.repoName()
	if repo != "" && strings.HasPrefix(s, "#") {
		return row{Repo: repo, Kind: kind, Number: n}, nil
	}
	if repo == "" || arg(a.last, 0) == kind && arg(a.last, 1) == "global" || arg(a.last, 0) == "search" && arg(a.last, 1) == kind {
		if !strings.HasPrefix(s, "#") {
			return a.selected(kind, s)
		}
		var match row
		var choices []string
		for i, r := range a.rows {
			if r.Kind == kind && r.Number == n {
				match = r
				choices = append(choices, fmt.Sprintf("open %02d (%s)", i+1, clean(r.Repo)))
			}
		}
		switch len(choices) {
		case 0:
			return row{}, fmt.Errorf("#%d missing from this list · open a repository or refresh", n)
		case 1:
			return match, nil
		default:
			return row{}, fmt.Errorf("#%d matches multiple repositories · %s", n, strings.Join(choices, " or "))
		}
	}
	return row{Repo: repo, Kind: kind, Number: n}, nil
}
func object(r row) string { return fmt.Sprintf("/repos/%s/issues/%d", r.Repo, r.Number) }
func pull(r row) string   { return fmt.Sprintf("/repos/%s/pulls/%d", r.Repo, r.Number) }
func (a *App) patches(v item) {
	for _, f := range v.Files {
		a.print("\n  %s\n", clean(f.Filename))
		for _, l := range strings.Split(console.Safe(f.Patch), "\n") {
			col := console.Soft
			if strings.HasPrefix(l, "+") {
				col = console.Mint
			} else if strings.HasPrefix(l, "-") {
				col = console.Coral
			}
			a.print("%s\n", a.Paint(col, l))
		}
	}
}
func (a *App) prDiff(r row) error {
	var v item
	if e := a.client.Get(a.ctx, pull(r)+"/files?per_page=100", &v.Files); e != nil {
		return e
	}
	a.patches(v)
	if len(v.Files) == 100 {
		a.printHint("First 100 files only")
	}
	return nil
}
func (a *App) commitInfo(r row) error {
	var v item
	if e := a.client.Get(a.ctx, "/repos/"+r.Repo+"/commits/"+esc(r.ID), &v); e != nil {
		return e
	}
	a.print("  %s\n", console.Safe(v.Commit.Message))
	a.patches(v)
	return nil
}
