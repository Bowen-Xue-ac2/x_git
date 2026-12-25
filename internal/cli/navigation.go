package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

// A discussion can be opened without loading any Git trees. Keep its base
// repository separate from the checked-out revision used for edits.
type repoTab struct {
	repo, kind string
	number     int
}

func (a *App) startPage(args ...string) {
	a.last, a.tab, a.links = args, repoTab{}, nil
}

func (a *App) repoName() string {
	if a.tab.repo != "" {
		return a.tab.repo
	}
	return a.here.Repo
}

func (a *App) checkRepo(repo string) error {
	if !validRepo(repo) {
		return errors.New("choose a repository first")
	}
	if len(a.changes) != 0 && !strings.EqualFold(repo, a.here.Repo) {
		return errors.New("finish or discard changes before switching repositories")
	}
	return nil
}

func (a *App) focus(tab repoTab) {
	if a.here.Repo != "" && !strings.EqualFold(a.here.Repo, tab.repo) {
		a.prev, a.here = a.here, location{}
	}
	a.tab, a.localPath, a.links = tab, "", nil
}

const repoBar = "cd repo  ·  cd issue  ·  cd pr  ·  cd ..  ·  cd <Tab>"

func (a *App) repoNav() {
	if !a.jsonOut {
		a.print("  %s\n", a.Strong(console.Sky, repoBar))
	}
}

func (a *App) code(index string) error {
	repo := a.repoName()
	if index != "" {
		r, err := a.pick(index)
		if err != nil {
			return err
		}
		repo = r.Repo
		if r.Kind == "repo" {
			repo = r.Name
		}
	}
	if err := a.checkRepo(repo); err != nil {
		return err
	}
	if strings.EqualFold(a.here.Repo, repo) && a.here.Tree != "" {
		to := a.here
		to.Dir = ""
		return a.move(to)
	}
	return a.enter(repo, "", "")
}

func (a *App) discussionList(kind, repo, state string) error {
	if repo == "" {
		repo = "global"
	}
	return a.run([]string{kind, repo, state})
}

// cd accepts only read routes. Never forward pasted command text to a write verb.
func (a *App) changePage(parts []string) error {
	dest := strings.Join(parts, " ")
	first := strings.ToLower(arg(parts, 0))
	if isAddress(dest) {
		return a.follow(dest)
	}
	if linkID.MatchString(dest) {
		return a.link(dest[1:])
	}
	if strings.HasPrefix(dest, "~/") && validRepo(dest[2:]) {
		return a.enter(dest[2:], "", "")
	}
	switch first {
	case "repo", "code":
		if len(parts) > 2 {
			return errors.New("cd repo [N|OWNER/REPO]")
		}
		key := arg(parts, 1)
		if validRepo(key) {
			return a.enter(key, "", "")
		}
		if key == "" && a.repoName() == "" {
			return a.run([]string{"repo", "all"})
		}
		return a.code(key)
	case "link", "links":
		if len(parts) > 2 {
			return errors.New("cd link L1")
		}
		return a.link(arg(parts, 1))
	case "issue", "issues", "pr", "pulls", "prs":
		kind := "pr"
		if first == "issue" || first == "issues" {
			kind = "issue"
		}
		if len(parts) > 2 {
			return errors.New("cd " + kind + " [#N|N|open|closed|all]")
		}
		key := arg(parts, 1)
		switch key {
		case "", "open", "closed", "all", "global":
			return a.run([]string{kind, key})
		}
		if validRepo(key) {
			return a.discussionList(kind, key, "open")
		}
		if selected, err := a.selected(kind, key); err == nil {
			return a.thread(selected)
		}
		item, err := a.numbered(kind, key)
		if err != nil {
			return err
		}
		return a.thread(item)
	}
	for i, r := range a.rows {
		if r.Kind == "file" && (r.Name == dest || r.Path == dest) {
			return a.open(strconv.Itoa(i + 1))
		}
		if validRepo(dest) && strings.EqualFold(r.Repo, dest) {
			return a.code(strconv.Itoa(i + 1))
		}
	}
	if validRepo(dest) && a.tab.repo != "" {
		return a.enter(dest, "", "")
	}
	return a.cd(dest)
}

func (a *App) cdHints(words []string) []console.Hint {
	var out []console.Hint
	seen := map[string]bool{}
	add := func(text, description string) {
		if text == "" || seen[text] || clean(text) != text || strings.ContainsAny(text, " \t\"'") {
			return
		}
		seen[text] = true
		out = append(out, console.Hint{Text: text, Description: clean(description)})
	}
	mode := strings.ToLower(arg(words, 1))
	if mode == "" || mode == "link" || mode == "links" {
		for i, link := range a.links {
			add(fmt.Sprintf("L%d", i+1), link.label)
		}
	}
	if mode == "" {
		add("repo", "Code")
		add("pr", "Pull requests")
		add("issue", "Issues")
		add("..", "Previous page")
		add("home", "X_WORK")
		for _, link := range a.links {
			add(link.target, link.label)
		}
	}
	if mode == "link" || mode == "links" {
		return out
	}
	if mode == "pr" || mode == "issue" {
		for _, s := range []string{"open", "closed", "all", "global"} {
			add(s, mode)
		}
	}
	for i, r := range a.rows {
		if (mode == "pr" || mode == "issue") && r.Kind != mode {
			continue
		}
		if mode == "repo" && r.Kind != "repo" && !validRepo(r.Repo) {
			continue
		}
		if mode == "" && !strings.Contains(" repo dir local file pr issue notice event branch commit cs release run user ", " "+r.Kind+" ") {
			continue
		}
		add(fmt.Sprintf("%02d", i+1), r.Name)
		if mode == "repo" || mode == "" {
			if r.Kind == "repo" {
				add(r.Name, "repository")
			} else if validRepo(r.Repo) && r.Repo != a.here.Repo {
				add(r.Repo, "repository")
			}
		}
		if mode == "" && (r.Kind == "file" || r.Kind == "dir") {
			add(r.Name, r.Kind)
		}
		if mode != "repo" && r.Number > 0 && (r.Kind == "issue" || r.Kind == "pr" || r.Path == "Issue" || r.Path == "PullRequest") {
			if mode == "" && validRepo(r.Repo) {
				add(fmt.Sprintf("%s#%d", r.Repo, r.Number), r.Name)
			}
			if a.repoName() == r.Repo || mode != "" {
				add(fmt.Sprintf("#%d", r.Number), r.Name)
			}
		}
	}
	return out
}

func (a *App) discussionScope(p, s string) (string, string, error) {
	repo, state := a.repoName(), p
	switch {
	case p == "global":
		repo, state = "", s
	case validRepo(p):
		repo, state = p, s
	case s != "":
		return "", "", errors.New("use pr or issue [OWNER/REPO] [open|closed|all]")
	}
	if state == "" || state == "list" {
		state = "open"
	}
	if state != "open" && state != "closed" && state != "all" {
		return "", "", fmt.Errorf("unknown state %q · use open, closed or all", clean(state))
	}
	if repo != "" {
		if err := a.checkRepo(repo); err != nil {
			return "", "", err
		}
	}
	return repo, state, nil
}
