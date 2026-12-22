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
	ID                                                                                                                               any
	Login, Name, Path, SHA, Description, Language, Title, Body, State, Status, Conclusion, Reason, HTMLURL, Message, Patch, Filename string
	FullName                                                                                                                         string `json:"full_name"`
	URL                                                                                                                              string `json:"html_url"`
	RepoURL                                                                                                                          string `json:"repository_url"`
	Display                                                                                                                          string `json:"display_title"`
	Tag                                                                                                                              string `json:"tag_name"`
	Number                                                                                                                           int
	Private, Unread                                                                                                                  bool
	User                                                                                                                             struct{ Login string }
	Repository                                                                                                                       struct {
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
		if p != "" {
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
		if repo == "" {
			search(c, "issues", "is:open is:"+c+" involves:@me")
			break
		}
		kind = c
		target = base + "/issues"
		if c == "pr" {
			target = base + "/pulls"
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
			return errors.New("cs list | status N | new | start N | stop N | delete N")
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
			r.Info = x.Status + " " + x.Conclusion
			r.Name = x.Name + " · " + x.Display
		case "cs":
			r.Info = x.State + " · " + r.Repo
		}
		rows = append(rows, r)
	}
	a.last = args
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
	if e != nil || n < 1 || a.here.Repo == "" {
		return row{}, errors.New("enter a repository and use a GitHub issue or PR number")
	}
	return row{Repo: a.here.Repo, Kind: kind, Number: n}, nil
}
func object(r row) string { return fmt.Sprintf("/repos/%s/issues/%d", r.Repo, r.Number) }
func pull(r row) string   { return fmt.Sprintf("/repos/%s/pulls/%d", r.Repo, r.Number) }
func (a *App) thread(r row) error {
	if r.Number <= 0 || !validRepo(r.Repo) || r.Kind == "notice" && r.Path != "Issue" && r.Path != "PullRequest" {
		a.print("  %s · %s\n", clean(r.Name), clean(r.Info))
		return nil
	}
	var v item
	if e := a.client.Get(a.ctx, object(r), &v); e != nil {
		return e
	}
	if r.Kind == "pr" || r.Path == "PullRequest" {
		var pr item
		if err := a.client.Get(a.ctx, pull(r), &pr); err != nil {
			return err
		}
		a.print("  Head  %s\n", clean(pr.Head.SHA))
	}
	a.print("\n  %s · %s#%d · @%s · %s\n%s\n", a.Strong(console.Mint, clean(v.Title)), r.Repo, r.Number, clean(v.User.Login), clean(v.State), console.Safe(v.Body))
	var msgs []item
	if e := a.client.Get(a.ctx, object(r)+"/comments?per_page=100", &msgs); e != nil {
		return e
	}
	for _, m := range msgs {
		a.print("\n  %s\n%s\n", a.Paint(console.Sky, "@"+clean(m.User.Login)), console.Safe(m.Body))
	}
	if len(msgs) == 100 {
		a.printHint("Showing first 100 comments")
	}
	return nil
}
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
func (a *App) checks(r row) error {
	var pr item
	if e := a.client.Get(a.ctx, pull(r), &pr); e != nil {
		return e
	}
	var v struct {
		Checks []item `json:"check_runs"`
	}
	if e := a.client.Get(a.ctx, a.baseURL()+"/commits/"+esc(pr.Head.SHA)+"/check-runs", &v); e != nil {
		return e
	}
	for _, x := range v.Checks {
		a.print("  %s · %s\n", clean(x.Name), clean(x.Status+" "+x.Conclusion))
	}
	return nil
}
