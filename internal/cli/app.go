package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const version = "X_WORK β"

type config struct {
	Active   string
	Accounts []string
	Pins     map[string][]string
	Shared   map[string]bool
}
type row struct {
	recent                                *hub.Event
	Kind, Name, Path, Repo, ID, Info, Ref string
	Number                                int
}
type location struct{ Repo, Ref, Dir, SHA, Tree string }
type App struct {
	timeline timeline
	console.Streams
	ctx                 context.Context
	client              *hub.Client
	cfg                 config
	cfgFile, user       string
	view                string
	width               int
	loop, demo, jsonOut bool
	here, prev          location
	tab                 repoTab
	links               []pageLink
	localPath           string
	rows                []row
	last                []string
	page                int
	changes             map[string]*change
	pending             string
	draftID             string
	demoPins            *pinPlan
	pinBrowser          func(pinPlan, bool) error
}

func clean(s string) string { return strings.Join(strings.Fields(console.Safe(s)), " ") }
func short(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:max(0, n-1)]) + "…"
	}
	return s
}
func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
func tail(args []string, i int) string {
	if i >= len(args) {
		return ""
	}
	return strings.Join(args[i:], " ")
}
func (a *App) print(format string, v ...any) { fmt.Fprintf(a.Out, format, v...) }
func (a *App) mode() string {
	if a.demo {
		return "DEMO · OFFLINE"
	}
	if a.user != "" {
		return "@" + clean(a.user)
	}
	return "PUBLIC"
}
func (a *App) json(v any) error { return json.NewEncoder(a.Out).Encode(v) }
func (a *App) listRows() {
	a.listRowsFrom(0)
}
func (a *App) listRowsFrom(start int) {
	for i := start; i < len(a.rows); i++ {
		r := a.rows[i]
		color := map[string]string{"repo": console.Sky, "dir": console.Azure, "file": console.Soft, "pr": console.Iris, "issue": console.Mint, "notice": console.Amber, "run": console.Mint, "cs": console.Iris, "commit": console.Amber, "branch": console.Iris, "user": console.Sky, "release": console.Mint}[r.Kind]
		if color == "" {
			color = console.Sky
		}
		name := short(clean(r.Name), max(15, a.width-18))
		a.print("  %s  %s %s", a.Paint(console.Steel, fmt.Sprintf("%02d", i+1)), a.Paint(color, fmt.Sprintf("%-7s", r.Kind)), a.Strong(color, name))
		if left := a.width - 18 - len([]rune(name)); left > 5 && r.Info != "" {
			a.print("  %s", a.Paint(console.Steel, short(clean(r.Info), left)))
		}
		a.print("\n")
	}
}
func (a *App) show(title string, rows []row) error {
	a.rows = rows
	if a.jsonOut {
		if rows == nil {
			rows = []row{}
		}
		return a.json(rows)
	}
	a.print("\n  %s  %s\n", a.Strong(console.Mint, "◆"), a.Strong(console.Iris, clean(title)))
	if len(rows) == 0 {
		a.print("  No entries.\n")
	}
	a.listRows()
	if len(rows) == 30 {
		a.print("  next · page %d\n", a.page)
	}
	return nil
}
func (a *App) path() string {
	if a.tab.repo != "" {
		p := "~/" + a.tab.repo + "/" + map[string]string{"pr": "pulls", "issue": "issues", "file": "blob", "commit": "commit"}[a.tab.kind]
		if a.tab.number > 0 {
			p += "/" + strconv.Itoa(a.tab.number)
		}
		return p
	}
	return a.codePath()
}
func (a *App) codePath() string {
	if a.localPath != "" {
		return "local " + a.localPath
	}
	if a.here.Repo == "" {
		return "~"
	}
	return "~/" + a.here.Repo + "/" + a.here.Dir + " [" + a.here.Ref + "]"
}
func (a *App) prefix() string {
	p := clean(a.path())
	if a.demo {
		p = "demo " + p
	}
	if len(a.changes) > 0 {
		p += " *"
	}
	return "x_git " + short(p, 55)
}

var commands = strings.Fields("home profile month week day year heatmap radar login account logout auth repo clone stars pin unpin star unstar refresh next prev open cd pwd ls tree find branch cat raw head tail download log history diff blame search grep inbox unread mentions assigned review read done mute issue pr reply close reopen assign label approve changes comment merge actions release cs vim touch mkdir rm mv upload status add discard commit push help exit")

func init() {
	commands = append(commands, "code", "issues", "pulls", "links", "link")
	commands = append(commands, "drafts", "recover")
	commands = append(commands, "md", "draft", "ready", "unlabel", "ci", "sync", "local", "act", "activity", "filter")
}
func (a *App) hints(words []string) []console.Hint {
	var h []console.Hint
	if len(words) == 1 && (words[0] == "help" || words[0] == "?") {
		return a.hints(nil)
	}
	if len(words) == 0 {
		for _, c := range commands {
			h = append(h, console.Hint{Text: c})
		}
		return h
	}
	if words[0] == "act" || words[0] == "activity" || words[0] == "filter" {
		return a.timeline.hints(words)
	}
	if words[0] == "cd" {
		return a.cdHints(words)
	}
	if words[0] == "link" {
		for i, target := range a.links {
			h = append(h, console.Hint{Text: strconv.Itoa(i + 1), Description: clean(target.target)})
		}
		return h
	}
	if words[0] == "issue" || words[0] == "pr" || words[0] == "issues" || words[0] == "pulls" {
		for _, state := range []string{"open", "closed", "all", "global"} {
			h = append(h, console.Hint{Text: state})
		}
	}
	if words[0] == "local" {
		if len(words) == 1 {
			for _, s := range strings.Fields("scan here status gh sync publish bundle") {
				h = append(h, console.Hint{Text: s})
			}
		} else if words[1] == "sync" || words[1] == "publish" {
			h = append(h, console.Hint{Text: "--apply", Description: "Write to the selected repository"})
		}
		for i, r := range a.rows {
			if r.Kind == "local" {
				h = append(h, console.Hint{Text: strconv.Itoa(i + 1), Description: clean(r.Name)})
			}
		}
		return h
	}
	for _, v := range map[string][]string{"repo": {"open", "private", "public", "org", "owned", "all"}, "search": {"repo", "code", "pr", "user", "issue", "commit"}, "cs": {"list", "status", "start", "stop", "new", "delete"}, "pr": {"new", "diff", "checks"}, "actions": {"logs", "watch", "rerun"}}[words[0]] {
		h = append(h, console.Hint{Text: v})
	}
	if len(words) == 1 {
		if words[0] == "sync" {
			return []console.Hint{{Text: "--apply", Description: "Save profile pins"}, {Text: "--check", Description: "Check the browser without saving"}, {Text: "--discard", Description: "Drop staged pin changes"}}
		}
		if v := map[string]string{"cs": "ssh", "ci": "rerun", "review": "request"}[words[0]]; v != "" {
			h = append(h, console.Hint{Text: v})
		}
	}
	if words[0] == "account" {
		for _, s := range a.cfg.Accounts {
			h = append(h, console.Hint{Text: s})
		}
		return h
	}
	for i, r := range a.rows {
		h = append(h, console.Hint{Text: strconv.Itoa(i + 1), Description: clean(r.Name)})
		if (r.Kind == "file" || r.Kind == "dir" || r.Kind == "repo" || r.Kind == "branch") && clean(r.Name) == r.Name && !strings.ContainsAny(r.Name, " \"'") {
			h = append(h, console.Hint{Text: r.Name, Description: r.Kind})
		}
	}
	return h
}
func Command(s console.Streams) *cobra.Command {
	a := &App{Streams: s, width: 96, page: 1}
	var plain bool
	setDisplay := func() {
		if w, _, e := term.GetSize(int(os.Stdout.Fd())); e == nil && w > 0 {
			a.width = max(w, 28)
		}
		if plain || a.jsonOut {
			a.Color = false
		}
	}
	cmd := &cobra.Command{Use: "x_git [command]", Short: "GitHub in your terminal", Version: version, SilenceUsage: true, SilenceErrors: true, RunE: func(cmd *cobra.Command, args []string) error {
		a.ctx = cmd.Context()
		setDisplay()
		// Help must also work without a profile, a keyring or a network.
		if topic, ok := helpTopic(args); ok {
			return a.showHelp(topic)
		}
		if a.demo {
			a.client = hub.Demo()
			a.user = "demo"
		} else {
			d, e := os.UserConfigDir()
			if e != nil {
				return e
			}
			a.cfgFile = filepath.Join(d, "x_git", "accounts.json")
			a.loadView()
			if b, e := os.ReadFile(a.cfgFile); e == nil {
				if json.Unmarshal(b, &a.cfg) != nil {
					return errors.New("invalid x_git account file")
				}
			} else if !os.IsNotExist(e) {
				return e
			}
			if arg(args, 0) == "local" && arg(args, 1) != "gh" && arg(args, 1) != "publish" {
				a.client = hub.New("")
			} else if e := a.connect(); e != nil {
				return e
			}
		}
		if a.cfg.Pins == nil {
			a.cfg.Pins = map[string][]string{}
		}
		if len(args) > 0 {
			return a.run(args)
		}
		if a.jsonOut {
			return a.run([]string{"profile"})
		}
		a.loop = true
		if a.TTY {
			a.mountTodo()
			if e := a.startup(); e != nil {
				return e
			}
		}
		a.CanExit = func() bool { return len(a.changes) == 0 }
		return a.Loop(a.prefix, a.hints, a.run)
	}}
	cmd.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		setDisplay()
		if err := a.showHelp(cmd.Flags().Args()); err != nil {
			fmt.Fprintln(cmd.ErrOrStderr(), err)
		}
	})
	cmd.Flags().BoolVar(&a.demo, "demo", false, "offline sample account")
	cmd.Flags().BoolVar(&plain, "no-color", false, "plain colors")
	cmd.Flags().BoolVar(&a.jsonOut, "json", false, "JSON profile and lists")
	cmd.Flags().SetInterspersed(false)
	cmd.SetOut(s.Out)
	cmd.SetErr(s.Err)
	return cmd
}
func (a *App) pick(s string) (row, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > len(a.rows) {
		return row{}, errors.New("choose a number from the current list")
	}
	return a.rows[n-1], nil
}
func (a *App) run(args []string) error {
	if len(args) == 0 {
		return nil
	}
	if isAddress(args[0]) {
		return a.follow(args[0])
	}
	if topic, ok := helpTopic(args); ok {
		return a.showHelp(topic)
	}
	c := strings.ToLower(args[0])
	p := arg(args, 1)
	switch c {
	case "issues":
		return a.run(append([]string{"issue"}, args[1:]...))
	case "pulls", "prs":
		return a.run(append([]string{"pr"}, args[1:]...))
	case "links", "link":
		return a.link(p)
	case "code":
		return a.code(p)
	case "repo":
		if p == "." || p == "" && a.tab.repo != "" {
			return a.code("")
		}
		if _, err := strconv.Atoi(p); err == nil {
			return a.code(p)
		}
	case "cd":
		return a.changePage(args[1:])
	case "open":
		if linkID.MatchString(p) {
			return a.link(p[1:])
		}
		if isAddress(p) {
			return a.follow(p)
		}
		if (p == "repo" || p == "code") && a.tab.repo != "" {
			return a.code("")
		}
		if len(args) == 2 && (p == "pr" || p == "pulls" || p == "issues" || p == "issue") {
			return a.run(args[1:])
		}
	}
	if linkID.MatchString(c) {
		return a.link(c[1:])
	}
	if c == "drafts" || c == "recover" {
		return a.recoverChanges(args)
	}
	if c == "todo" {
		return a.todoCommand(args[1:])
	}
	if a.Panel != nil && (c == "login" || ((c == "cs" || c == "codespace") && p == "ssh")) {
		oldOut, oldErr := a.Out, a.Err
		a.Out, a.Err = os.Stdout, os.Stderr
		defer func() { a.Out, a.Err = oldOut, oldErr }()
	}
	if c == "act" || c == "activity" || c == "filter" {
		return a.recent(c, args[1:])
	}
	if c == "local" {
		return a.local(args[1:])
	}
	if c == "status" && a.localPath != "" {
		return a.local([]string{"status"})
	}
	if c == "month" || c == "week" || c == "year" || c == "day" {
		if len(args) > 2 {
			return errors.New("use month [YYYY-MM], week [YYYY-MM-DD], day YYYY-MM-DD or year")
		}
		return a.contributions(c, p, 0)
	}
	if c == "q" || c == "quit" || c == "exit" {
		return errors.New("unsaved draft · use status, or quit! to discard and exit")
	}
	if c == "clone" {
		return a.clone(args)
	}
	if c == "repo" && (p == "new" || p == "fork") {
		return a.write(args)
	}
	if _, e := strconv.Atoi(c); e == nil {
		return a.run([]string{"open", c})
	}
	if c == "next" || c == "prev" || c == "refresh" {
		if c == "refresh" && a.tab.number != 0 {
			a.client.Clear()
			return a.thread(row{Repo: a.tab.repo, Kind: a.tab.kind, Number: a.tab.number})
		}
		if arg(a.last, 0) == "act" {
			return a.recent(c, nil)
		}
		if len(a.last) == 0 {
			return a.home("")
		}
		if a.last[0] == "chart" || a.last[0] == "profile" && c != "refresh" {
			move := map[string]int{"prev": -1, "next": 1}[c]
			if c == "refresh" {
				a.client.Clear()
			}
			return a.contributions(a.defaultView(), arg(a.last, 2), move)
		}
		if c == "refresh" {
			a.client.Clear()
			if a.last[0] == "ls" && a.here.Repo != "" && len(a.changes) == 0 {
				return a.enter(a.here.Repo, a.here.Ref, a.here.Dir)
			}
		} else if c == "next" {
			a.page++
		} else {
			a.page = max(1, a.page-1)
		}
		return a.dispatch(a.last)
	}
	if c == "pwd" {
		a.print("%s\n", a.path())
		return nil
	}
	if c == ".." || c == "/" && p == "" {
		return a.run([]string{"cd", c})
	}
	if c == "login" || c == "account" || c == "logout" || c == "auth" {
		return a.accounts(c, p)
	}
	if c == "home" || c == "profile" || c == "radar" || c == "heatmap" {
		if c == "home" && (a.here.Repo != "" || a.localPath != "") {
			return a.cd("/")
		}
		if a.jsonOut {
			prof, e := a.client.Profile(a.ctx, strings.TrimPrefix(p, "@"))
			if e != nil {
				return e
			}
			return a.json(prof)
		}
		return a.home(p)
	}
	if c == "md" {
		return a.file("md", tail(args, 1), "")
	}
	if c == "read" && len(args) == 2 {
		if r, err := a.pick(p); err == nil {
			switch r.Kind {
			case "event":
				return a.openEvent(r, p, true)
			case "issue", "pr":
				return a.thread(r)
			case "file":
				return a.open(p)
			}
		}
	}
	if c == "draft" || c == "ready" || c == "ci" || c == "unlabel" || c == "review" && p != "" {
		return a.prAction(args)
	}
	if c == "open" {
		return a.open(p)
	}
	if c == "branch" && p != "" {
		return a.enter(a.here.Repo, p, "")
	}
	if c == "repo" && (p == "open" || strings.Contains(p, "/")) {
		if p == "open" {
			p = arg(args, 2)
		}
		if isAddress(p) {
			return a.follow(p)
		}
		return a.enter(p, "", "")
	}
	if c == "pin" || c == "unpin" || c == "sync" {
		return a.pins(c, args[1:])
	}
	if c == "cat" || c == "head" || c == "tail" || c == "raw" || c == "download" || c == "blame" {
		return a.file(c, p, arg(args, 2))
	}
	if strings.Contains(" vim touch mkdir upload mv rm status add discard commit push ", " "+c+" ") || c == "diff" && p == "" {
		return a.edit(args)
	}
	if c == "cs" && (p == "start" || p == "stop" || p == "ssh") {
		return a.csSession(args)
	}
	if isWrite(c, p) {
		return a.write(args)
	}
	before := a.page
	a.page = 1
	err := a.dispatch(args)
	if err != nil || (c == "issue" || c == "pr") && a.tab.number != 0 {
		a.page = before
	}
	return err
}
func (a *App) dispatch(args []string) error {
	c, p := strings.ToLower(args[0]), arg(args, 1)
	switch c {
	case "local":
		return a.local(args[1:])
	case "sync":
		return a.pins("sync", nil)
	case "profile":
		return a.home(p)
	case "ls", "tree", "find":
		return a.directory(c, p)
	case "repo", "stars", "search", "/", "grep", "inbox", "unread", "mentions", "assigned", "review", "issue", "pr", "actions", "release", "cs", "branch", "log", "history", "diff":
		return a.browse(c, args)
	}
	return fmt.Errorf("unknown command %q · type ?", clean(c))
}
