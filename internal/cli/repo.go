package cli

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var repoRE = regexp.MustCompile("^[a-zA-Z0-9-]+/[a-zA-Z0-9._-]+$")

func validRepo(name string) bool { return repoRE.MatchString(name) && path.Clean(name) == name }
func esc(v string) string        { return url.PathEscape(v) }
func escPath(s string) string {
	parts := strings.Split(s, "/")
	for i, v := range parts {
		parts[i] = esc(v)
	}
	return strings.Join(parts, "/")
}
func (a *App) baseURL() string { return "/repos/" + a.here.Repo }
func (a *App) enter(repo, ref, dir string) error {
	repo = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(repo), "https://github.com/"), "/")
	if !validRepo(repo) {
		return errors.New("use repo open OWNER/REPO")
	}
	if len(a.changes) > 0 {
		return errors.New("finish or discard changes before switching repositories or branches")
	}
	base := "/repos/" + repo
	if ref == "" {
		var r struct {
			Default string `json:"default_branch"`
		}
		if e := a.client.Get(a.ctx, base, &r); e != nil {
			return e
		}
		ref = r.Default
	}
	var h struct {
		SHA    string
		Commit struct{ Tree struct{ SHA string } }
	}
	if e := a.client.Get(a.ctx, base+"/commits/"+esc(ref), &h); e != nil {
		return e
	}
	if h.SHA == "" || h.Commit.Tree.SHA == "" {
		return errors.New("no revision to browse")
	}
	return a.move(location{repo, ref, dir, h.SHA, h.Commit.Tree.SHA})
}
func (a *App) move(to location) error {
	old, local := a.here, a.localPath
	a.here, a.localPath = to, ""
	if e := a.directory("ls", ""); e != nil {
		a.here, a.localPath = old, local
		return e
	}
	if old != to {
		a.prev = old
	}
	return nil
}
func (a *App) cd(s string) error {
	// The interactive shell restores its bookmark. In plain mode replay only
	// the read-only list behind the detail, never the preceding user command.
	if s == ".." && a.tab.repo != "" {
		if a.tab.number > 0 && arg(a.last, 0) == "act" {
			return a.recent("act", []string{"back"})
		}
		if a.tab.number > 0 && len(a.last) != 0 && !(a.last[0] == "ls" && a.here.Repo == "") {
			return a.dispatch(a.last)
		}
		if a.tab.number > 0 {
			return a.discussionList(a.tab.kind, a.tab.repo, "open")
		}
		return a.code("")
	}
	if s == "-" && a.prev.Repo != "" {
		if (a.prev.Repo != a.here.Repo || a.prev.SHA != a.here.SHA || a.prev.Ref != a.here.Ref) && len(a.changes) > 0 {
			return errors.New("draft pending")
		}
		return a.move(a.prev)
	}
	if s == "/" || s == "~" || s == "" || s == ".." && a.here.Dir == "" {
		if len(a.changes) != 0 {
			return errors.New("draft pending · use status")
		}
		a.prev = a.here
		a.here = location{}
		a.localPath = ""
		return a.home("")
	}
	if r, e := a.pick(s); e == nil {
		switch r.Kind {
		case "local":
			return a.local([]string{r.Path})
		case "repo":
			return a.enter(r.Name, "", "")
		case "dir":
			s = "/" + r.Path
		case "pr", "issue", "notice":
			return a.thread(r)
		case "file", "branch", "event", "user", "run", "release", "commit", "cs":
			return a.open(s)
		default:
			return errors.New("use open for a file or item")
		}
	}
	for _, r := range a.rows {
		if r.Kind == "repo" && (strings.EqualFold(s, r.Name) || strings.EqualFold(s, path.Base(r.Name))) {
			return a.enter(r.Name, "", "")
		}
	}
	if a.here.Repo == "" {
		return a.enter(s, "", "")
	}
	dest := a.here
	dest.Dir = a.abs(s)
	return a.move(dest)
}
func (a *App) abs(s string) string {
	if strings.HasPrefix(s, "/") {
		return strings.TrimPrefix(path.Clean(s), "/")
	}
	return strings.TrimPrefix(path.Join("/", a.here.Dir, s), "/")
}
func (a *App) open(s string) error {
	r, e := a.pick(s)
	if e != nil {
		if validRepo(s) {
			return a.enter(s, "", "")
		}
		return e
	}
	switch r.Kind {
	case "event":
		return a.openEvent(r, s, false)
	case "repo", "dir", "local":
		return a.cd(s)
	case "file":
		switch strings.ToLower(path.Ext(r.Path)) {
		case ".md", ".markdown", ".mdown":
			return a.file("md", s, "")
		}
		return a.file("cat", s, "")
	case "branch":
		return a.enter(a.here.Repo, r.Name, "")
	case "user":
		return a.home(r.Name)
	case "cs":
		return a.csDetail(r)
	case "pr", "issue", "notice":
		return a.thread(r)
	case "commit":
		return a.commitInfo(r)
	case "run":
		return a.jobs(r)
	case "release":
		return a.assets(r)
	}
	return errors.New("no preview for this entry")
}

type treeItem struct {
	Path, Type, SHA, Mode string
	Size                  int
}

func (a *App) treeItems(sha string, recurse bool) ([]treeItem, error) {
	query := ""
	if recurse {
		query = "?recursive=1"
	}
	var t struct {
		Tree      []treeItem
		Truncated bool
	}
	if e := a.client.Get(a.ctx, a.baseURL()+"/git/trees/"+esc(sha)+query, &t); e != nil {
		return nil, e
	}
	if t.Truncated {
		return nil, errors.New("GitHub truncated the tree · cd into a smaller directory")
	}
	return t.Tree, nil
}
func (a *App) directory(cmd, q string) error {
	if a.tab.repo != "" && a.here.Repo == "" && cmd == "ls" {
		return a.code("")
	}
	if a.here.Repo == "" {
		return a.browse("repo", []string{"repo"})
	}
	sha := a.here.Tree
	if a.here.Dir != "" {
		for _, part := range strings.Split(a.here.Dir, "/") {
			t, e := a.treeItems(sha, false)
			if e != nil {
				return e
			}
			sha = ""
			for _, f := range t {
				if f.Type == "tree" && f.Path == part {
					sha = f.SHA
					break
				}
			}
			if sha == "" {
				return errors.New("directory not found")
			}
		}
	}
	t, e := a.treeItems(sha, cmd != "ls")
	if e != nil {
		return e
	}
	sort.SliceStable(t, func(i, j int) bool { return t[i].Type == "tree" && t[j].Type != "tree" })
	var rows []row
	for _, f := range t {
		if cmd == "find" && !strings.Contains(strings.ToLower(f.Path), strings.ToLower(q)) {
			continue
		}
		r := row{Kind: "file", Name: f.Path, Repo: a.here.Repo, Path: path.Join(a.here.Dir, f.Path), ID: f.SHA, Ref: a.here.SHA, Info: fmt.Sprintf("%d B", f.Size)}
		if f.Type == "tree" {
			r.Kind = "dir"
			r.Name += "/"
			r.Info = ""
		} else if f.Type == "commit" {
			r.Kind = "submodule"
		}
		rows = append(rows, r)
	}
	a.startPage(cmd, q)
	a.repoNav()
	return a.show(a.codePath()+"  ·  "+short(a.here.SHA, 9), rows)
}
func (a *App) resolveFile(s string) (row, error) {
	if r, e := a.pick(s); e == nil {
		if r.Kind != "file" {
			return row{}, errors.New("choose a file")
		}
		return r, nil
	}
	if s == "" || a.here.Repo == "" {
		return row{}, errors.New("enter a repository and select a file")
	}
	return row{Kind: "file", Repo: a.here.Repo, Path: a.abs(s), Ref: a.here.SHA}, nil
}
func (a *App) source(r row) ([]byte, error) {
	target := "/repos/" + r.Repo + "/contents/" + escPath(r.Path)
	if r.Ref != "" {
		target += "?ref=" + url.QueryEscape(r.Ref)
	}
	if r.ID != "" {
		target = "/repos/" + r.Repo + "/git/blobs/" + esc(r.ID)
	}
	var b struct {
		Content, Encoding string
		Size              int
	}
	if e := a.client.Get(a.ctx, target, &b); e != nil {
		return nil, e
	}
	if b.Encoding != "base64" || b.Size > 10<<20 {
		return nil, errors.New("requires a regular blob under 10 MiB · try a listed file")
	}
	data, e := base64.StdEncoding.DecodeString(b.Content)
	if e != nil || len(data) != b.Size {
		return nil, errors.New("incomplete blob")
	}
	return data, nil
}
func (a *App) file(c, s, dest string) error {
	if r, e := a.pick(s); e == nil && r.Kind == "asset" && c == "download" {
		b, err := a.client.Archive(a.ctx, "/repos/"+r.Repo+"/releases/assets/"+r.ID)
		if err != nil {
			return err
		}
		return saveNew(dest, b)
	}
	r, e := a.resolveFile(s)
	if e != nil {
		return e
	}
	if c == "blame" {
		return a.blame(r)
	}
	var data []byte
	if x := a.changes[r.Path]; x != nil && r.Repo == a.here.Repo && r.Ref == a.here.SHA {
		if x.Remove {
			return errors.New("deleted in current draft")
		}
		data = x.Data
	} else {
		data, e = a.source(r)
	}
	if e != nil {
		return e
	}
	if c == "download" {
		return saveNew(dest, data)
	}
	if !readable(data) {
		return errors.New("binary file · use download N DEST")
	}
	a.links = nil
	return a.renderFile(r, data, c)
}
func readable(data []byte) bool { return utf8.Valid(data) && !strings.ContainsRune(string(data), 0) }
func (a *App) renderFile(r row, data []byte, c string) error {
	if c == "md" {
		a.markdownAt(string(data), markdownBase(r))
		a.linkHint()
		return nil
	}
	if c == "raw" && !a.TTY {
		_, e := a.Out.Write(data)
		return e
	}
	lines := strings.Split(console.Safe(string(data)), "\n")
	start, end := 0, len(lines)
	if c == "head" {
		end = min(end, 10)
	} else if c == "tail" {
		start = max(0, end-10)
	}
	for i := start; i < end; i++ {
		line := lines[i]
		if c != "raw" && a.Color {
			line = a.Paint(console.Steel, fmt.Sprintf("%4d  ", i+1)) + a.highlight(line)
		}
		a.print("%s\n", line)
	}
	return nil
}
func saveNew(dest string, data []byte) error {
	if dest == "" {
		return errors.New("provide a new destination filename")
	}
	f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	return ce
}

var tokens = regexp.MustCompile(`"[^"]*"|'[^']*'|//.*|#.*|\b(func|import|def|return|class|var|type|package|if|else|for|const|let|function|async|await|true|false|nil|int|string|bool|[0-9]+)\b`)

func (a *App) highlight(line string) string {
	return tokens.ReplaceAllStringFunc(line, func(v string) string {
		col := console.Iris
		switch v[0] {
		case '"', '\'':
			col = console.Sand
		case '/', '#':
			col = console.Mint
		default:
			if _, e := strconv.Atoi(v); e == nil {
				col = console.Amber
			}
		}
		return a.Paint(col, v)
	})
}
func (a *App) blame(r row) error {
	if a.client.Token == "" || r.Ref == "" {
		return errors.New("sign in and select a file from a repository")
	}
	parts := strings.Split(r.Repo, "/")
	query := `query($owner:String!,$repo:String!,$rev:String!,$file:String!){repository(owner:$owner,name:$repo){object(expression:$rev){... on Commit{blame(path:$file){ranges{startingLine endingLine commit{abbreviatedOid author{name}}}}}}}}`
	var res struct {
		Data struct {
			Repository struct {
				Object struct {
					Blame struct {
						Ranges []struct {
							StartingLine, EndingLine int
							Commit                   struct {
								AbbreviatedOid string
								Author         struct{ Name string }
							}
						}
					}
				}
			}
		}
	}
	e := a.client.Do(a.ctx, "POST", "/graphql", map[string]any{"query": query, "variables": map[string]string{"owner": parts[0], "repo": parts[1], "rev": r.Ref, "file": r.Path}}, &res)
	if e != nil {
		return e
	}
	rr := res.Data.Repository.Object.Blame.Ranges
	if len(rr) == 0 {
		return errors.New("no blame ranges available")
	}
	for _, b := range rr {
		a.print("  %d–%d  %s  %s\n", b.StartingLine, b.EndingLine, clean(b.Commit.AbbreviatedOid), clean(b.Commit.Author.Name))
	}
	return nil
}
