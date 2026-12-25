package cli

import (
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"regexp"
	"sort"
	"strings"
	"time"
)

var spans = regexp.MustCompile("\x60[^\x60]+\x60|\\*\\*[^*]+\\*\\*|\\[[^]]+\\]\\(https?://[^)]+\\)")

func (a *App) markdown(text string) {
	a.markdownAt(text, "")
}
func (a *App) markdownAt(text, base string) {
	fence := ""
	for _, line := range strings.Split(console.Safe(text), "\n") {
		trim := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trim, fence) && strings.Trim(trim, fence[:1]) == "" {
				fence = ""
				a.print("  ╰─\n")
			} else {
				a.print("  │ %s\n", a.Paint(console.Sand, line))
			}
			continue
		}
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fence = trim[:len(trim)-len(strings.TrimLeft(trim, trim[:1]))]
			a.print("  ╭─ %s\n", a.Paint(console.Steel, strings.TrimPrefix(trim, fence)))
			continue
		}
		line = a.markLinks(line, base)
		trim = strings.TrimSpace(line)
		prefix := "  "
		switch {
		case strings.HasPrefix(trim, "#") && strings.HasPrefix(strings.TrimLeft(trim, "#"), " "):
			a.print("\n  %s\n", a.Strong(console.Mint, trim))
			continue
		case strings.HasPrefix(trim, "> "):
			prefix += "│ "
			line = trim[2:]
		case strings.HasPrefix(trim, "- [ ] "):
			prefix += "☐ "
			line = trim[6:]
		case strings.HasPrefix(strings.ToLower(trim), "- [x] "):
			prefix += a.Paint(console.Mint, "☑ ")
			line = trim[6:]
		case strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* "):
			prefix += line[:len(line)-len(strings.TrimLeft(line, " \t"))] + "• "
			line = trim[2:]
		}
		line = spans.ReplaceAllStringFunc(line, func(s string) string {
			switch s[0] {
			case '*':
				return a.Strong(console.Iris, s[2:len(s)-2])
			case '`':
				return a.Paint(console.Amber, s[1:len(s)-1])
			}
			return a.Paint(console.Sky, strings.Replace(s[1:len(s)-1], "](", " → ", 1))
		})
		a.print("%s%s\n", prefix, line)
	}
}

type person struct{ Login string }
type activity struct {
	ID                                     int64
	Event, Body, State, Path, SHA, Message string
	Created                                string `json:"created_at"`
	Submitted                              string `json:"submitted_at"`
	User, Actor                            person
	Reviewer                               person `json:"requested_reviewer"`
	Assignee                               person
	Label                                  struct{ Name string }
	Author                                 struct{ Name, Date string }
	Line                                   int
}

func stamp(v string) string {
	if d, e := time.Parse(time.RFC3339, v); e == nil {
		return d.Local().Format("2006-01-02 15:04")
	}
	return clean(v)
}
func (a *App) events(url, kind string) (out []activity, err error) {
	for pageNo := 1; pageNo <= 20; pageNo++ {
		var batch []activity
		if err = a.client.Get(a.ctx, fmt.Sprintf("%s?per_page=100&page=%d", url, pageNo), &batch); err != nil {
			return out, err
		}
		for _, v := range batch {
			if kind != "" {
				v.Event = kind
			}
			if v.Created == "" {
				v.Created = v.Submitted
			}
			if v.Created == "" {
				v.Created = v.Author.Date
			}
			out = append(out, v)
		}
		if len(batch) < 100 {
			return out, nil
		}
	}
	return out, fmt.Errorf("showing first 2000 entries")
}
func (a *App) thread(r row) error {
	return a.threadAt(r, "")
}
func (a *App) threadAt(r row, anchor string) error {
	if r.Number <= 0 || !validRepo(r.Repo) || r.Kind == "notice" && r.Path != "Issue" && r.Path != "PullRequest" {
		a.print("  %s · %s\n", clean(r.Name), clean(r.Info))
		return nil
	}
	if err := a.checkRepo(r.Repo); err != nil {
		return err
	}
	var v struct {
		Title, Body, State string
		Created            string `json:"created_at"`
		User               person
		Labels             []struct{ Name string }
		Assignees          []person
		Pull               *struct{} `json:"pull_request"`
	}
	if err := a.client.Get(a.ctx, object(r), &v); err != nil {
		return err
	}
	isPR := r.Kind == "pr" || r.Path == "PullRequest" || v.Pull != nil
	typ, state := "Issue", v.State
	var pr pullInfo
	if isPR {
		typ = "PR"
		if err := a.client.Get(a.ctx, pull(r), &pr); err != nil {
			return err
		}
		if pr.Merged {
			state = "merged"
		} else if v.State == "open" {
			if pr.Draft {
				state = "draft"
			} else {
				state = "ready for review"
			}
		}
	}
	kind := "issue"
	if isPR {
		kind = "pr"
	}
	a.focus(repoTab{repo: r.Repo, kind: kind, number: r.Number})
	// A link may not be on the preceding list. Do not leave its unrelated
	// rows active under a different discussion's reply/review commands.
	found := false
	for _, selected := range a.rows {
		if selected.Number == r.Number && strings.EqualFold(selected.Repo, r.Repo) &&
			(selected.Kind == kind || selected.Kind == "notice" && (selected.Path == "Issue" || selected.Path == "PullRequest")) {
			found = true
			break
		}
	}
	if !found {
		a.rows = []row{{Kind: kind, Repo: r.Repo, Name: fmt.Sprintf("#%d %s", r.Number, clean(v.Title)), Number: r.Number}}
		r.Kind = kind
	}
	a.repoNav()
	a.print("\n  %s  %s#%d  ·  %s\n  %s\n", a.Strong(console.Iris, typ), r.Repo, r.Number, a.Strong(console.Mint, clean(state)), a.Strong(console.Sky, clean(v.Title)))
	var labels, assigned, reviewers []string
	for _, x := range v.Labels {
		labels = append(labels, clean(x.Name))
	}
	for _, x := range v.Assignees {
		assigned = append(assigned, "@"+clean(x.Login))
	}
	if isPR {
		for _, x := range pr.Reviewers {
			reviewers = append(reviewers, "@"+clean(x.Login))
		}
		for _, x := range pr.Teams {
			reviewers = append(reviewers, "team/"+clean(x.Slug))
		}
		a.print("  %s ← %s  ·  Head %s\n", clean(pr.Base.Ref), clean(pr.Head.Ref), clean(pr.Head.SHA))
	}
	for _, field := range []struct {
		name   string
		values []string
	}{{"Labels", labels}, {"Assignees", assigned}, {"Review requested", reviewers}} {
		if len(field.values) > 0 {
			a.print("  %s  %s\n", a.Paint(console.Steel, field.name), a.Paint(console.Amber, strings.Join(field.values, " · ")))
		}
	}
	a.print("\n  %s  @%s  %s\n", a.Strong(console.Mint, "◆ Description"), clean(v.User.Login), stamp(v.Created))
	if v.Body != "" {
		a.markdownAt(v.Body, fmt.Sprintf("https://github.com/%s/issues/%d", r.Repo, r.Number))
	}
	entries, err := a.events(object(r)+"/timeline", "")
	if err != nil {
		a.printHint("Timeline incomplete · " + err.Error())
		if len(entries) == 0 {
			entries, err = a.events(object(r)+"/comments", "commented")
			if err != nil {
				a.printHint("Comments unavailable · " + err.Error())
			}
		}
	}
	if isPR {
		inline, e := a.events(pull(r)+"/comments", "inline")
		if e != nil {
			a.printHint("Inline review comments incomplete · " + e.Error())
		}
		entries = append(entries, inline...)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Created < entries[j].Created })
	if anchor != "" {
		for _, entry := range entries {
			id := fmt.Sprint(entry.ID)
			if entry.ID > 0 && (anchor == "issuecomment-"+id || anchor == "discussion_r"+id || anchor == "pullrequestreview-"+id) {
				a.print("\n  %s  @%s\n", a.Strong(console.Mint, "Linked comment"), clean(entry.User.Login))
				a.markdown(entry.Body)
				break
			}
		}
	}
	a.print("\n  %s\n", a.Strong(console.Iris, "Conversation"))
	if len(entries) == 0 {
		a.print("  No activity yet\n")
	}
	comments := 0
	for _, x := range entries {
		who := x.User.Login
		if who == "" {
			who = x.Actor.Login
		}
		if who != "" {
			who = "@" + who
		} else {
			who = x.Author.Name
		}
		title, color := "", console.Sky
		switch x.Event {
		case "commented":
			comments++
			title = fmt.Sprintf("Comment %02d", comments)
		case "reviewed":
			title = "Review · " + strings.ReplaceAll(x.State, "_", " ")
			color = console.Iris
		case "inline":
			title = "Code comment · " + x.Path
			if x.Line > 0 {
				title += fmt.Sprintf(" L%d", x.Line)
			}
			color = console.Amber
		default:
			detail := x.Label.Name
			if x.Reviewer.Login != "" {
				detail = "@" + x.Reviewer.Login
			}
			if x.Assignee.Login != "" {
				detail = "@" + x.Assignee.Login
			}
			if x.SHA != "" {
				detail = short(x.SHA, 9) + " " + strings.Split(x.Message, "\n")[0]
			}
			a.print("  %s  %s  %s\n", a.Paint(console.Steel, "• "+stamp(x.Created)), clean(who), a.Paint(console.Steel, clean(strings.ReplaceAll(x.Event, "_", " ")+" "+detail)))
			continue
		}
		a.print("\n  %s  %s  %s\n", a.Strong(color, "╭─ "+clean(title)), a.Strong(console.Sky, clean(who)), stamp(x.Created))
		if x.Body != "" {
			a.markdownAt(x.Body, fmt.Sprintf("https://github.com/%s/issues/%d", r.Repo, r.Number))
		}
		a.print("  ╰────\n")
	}
	a.linkHint()
	if a.TTY {
		for i, selected := range a.rows {
			if selected.Repo != r.Repo || selected.Number != r.Number || selected.Kind != r.Kind {
				continue
			}
			n := fmt.Sprintf("%02d", i+1)
			if selected.Kind == "pr" {
				a.printHint("ci " + n + "  ·  review request " + n + " @USER  ·  draft " + n + " / ready " + n)
			}
			if selected.Kind == "pr" || selected.Kind == "issue" {
				a.printHint("reply " + n + " TEXT  ·  label " + n + " LABEL  ·  unlabel " + n + " LABEL")
			}
			break
		}
	}
	return nil
}
