package cli

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

type pageLink struct{ target, label string }

var (
	linkID   = regexp.MustCompile(`(?i)^L[1-9][0-9]*$`)
	issueRef = regexp.MustCompile(`^([A-Za-z0-9-]+/[A-Za-z0-9_.-]+)?#([1-9][0-9]*)$`)
	commitID = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)
	linkText = regexp.MustCompile("`[^`]+`" + `|\[[^]]+\]\([^)]+\)|https?://[^[:space:]<>()\[\]，。]+|(?:[A-Za-z0-9-]+/[A-Za-z0-9_.-]+)?#[1-9][0-9]*\b`)
)

func isAddress(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "github.com/") || issueRef.MatchString(s)
}

// Only resolve known GitHub pages. A pasted host, query or Markdown link is
// never an API endpoint, a shell command, or the recipient of a credential.
func githubPage(raw string) (*url.URL, []string, error) {
	if strings.HasPrefix(raw, "github.com/") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || strings.ContainsAny(u.Path, "\\\r\n\t\x00") {
		return nil, nil, errors.New("only https://github.com links open inside x_git")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for _, part := range parts {
		if part == "" || part == ".." || part == "." {
			return nil, nil, errors.New("invalid GitHub path")
		}
	}
	if len(parts) < 2 || !validRepo(strings.Join(parts[:2], "/")) {
		return nil, nil, errors.New("expected a GitHub repository link")
	}
	return u, parts, nil
}

func (a *App) follow(s string) error {
	if ref := issueRef.FindStringSubmatch(s); ref != nil {
		repo := ref[1]
		if repo == "" {
			repo = a.repoName()
		}
		if !validRepo(repo) {
			return errors.New("use OWNER/REPO#N or open a repository first")
		}
		s = "https://github.com/" + repo + "/issues/" + ref[2]
	}
	u, parts, err := githubPage(s)
	if err != nil {
		return err
	}
	repo := strings.Join(parts[:2], "/")
	if err = a.checkRepo(repo); err != nil {
		return err
	}
	if len(parts) == 2 {
		return a.enter(repo, "", "")
	}
	switch parts[2] {
	case "issues", "pulls", "pull":
		kind := "issue"
		if parts[2] != "issues" {
			kind = "pr"
		}
		if len(parts) == 3 {
			state := "open"
			for _, word := range strings.Fields(u.Query().Get("q")) {
				if word == "is:closed" || word == "state:closed" || word == "is:merged" {
					state = "closed"
				}
			}
			return a.discussionList(kind, repo, state)
		}
		n, e := strconv.Atoi(parts[3])
		if e != nil || n < 1 {
			return errors.New("invalid GitHub discussion number")
		}
		r := row{Repo: repo, Kind: kind, Number: n}
		if kind == "pr" && len(parts) > 4 && parts[4] == "files" {
			if err := a.prDiff(r); err != nil {
				return err
			}
			a.focus(repoTab{repo: repo, kind: kind, number: n})
			a.rows = []row{r}
			a.repoNav()
			return nil
		}
		return a.threadAt(r, u.Fragment)
	case "commit":
		if len(parts) != 4 || !commitID.MatchString(parts[3]) {
			return errors.New("expected a commit SHA")
		}
		if err := a.commitInfo(row{Repo: repo, ID: parts[3]}); err != nil {
			return err
		}
		a.focus(repoTab{repo: repo, kind: "commit"})
		a.rows = nil
		a.repoNav()
		return nil
	case "tree", "blob":
		if len(parts) < 4 || parts[2] == "blob" && len(parts) < 5 {
			return errors.New("missing revision or file path")
		}
		return a.followCode(repo, parts[2], parts[3:], u.Fragment)
	}
	return errors.New("unsupported GitHub page · use repo, issues, pull, tree, blob or commit")
}

func (a *App) link(id string) error {
	if id == "" {
		if len(a.links) == 0 {
			return errors.New("no internal links on this page")
		}
		for i, l := range a.links {
			a.print("  [L%d] %s\n", i+1, clean(l.target))
		}
		return nil
	}
	if isAddress(id) {
		return a.follow(id)
	}
	if linkID.MatchString(id) {
		id = id[1:]
	}
	n, e := strconv.Atoi(id)
	if e != nil || n < 1 || n > len(a.links) {
		return errors.New("choose L1, L2, … from links")
	}
	return a.follow(a.links[n-1].target)
}
func (a *App) linkHint() {
	if len(a.links) > 0 {
		a.printHint("cd L1 · cd L<Tab> · links · cd ..")
	}
}

func (a *App) markLinks(line, base string) string {
	return linkText.ReplaceAllStringFunc(line, func(raw string) string {
		if raw[0] == '`' || len(a.links) >= 500 {
			return raw
		}
		label, target := raw, raw
		tail := ""
		if raw[0] == '[' {
			name, href, _ := strings.Cut(raw[1:len(raw)-1], "](")
			label, target = name, href
			if base != "" && !isAddress(target) && !strings.HasPrefix(target, "#") {
				if b, e := url.Parse(base); e == nil {
					if ref, e := b.Parse(target); e == nil {
						target = ref.String()
					}
				}
			}
		} else if issueRef.MatchString(raw) {
			if raw[0] == '#' && validRepo(a.repoName()) {
				target = a.repoName() + raw
			}
		} else {
			target = strings.TrimRight(raw, ".,;:!?\"'")
			label, tail = target, raw[len(target):]
		}
		if issueRef.MatchString(target) {
			if target[0] == '#' && !validRepo(a.repoName()) {
				return raw
			}
		} else {
			_, parts, e := githubPage(target)
			if e != nil {
				return raw
			}
			if len(parts) > 2 {
				switch parts[2] {
				case "pull", "pulls", "issues", "blob", "tree", "commit":
				default:
					return raw
				}
			}
		}
		a.links = append(a.links, pageLink{target: target, label: label})
		return a.Paint(console.Sky, fmt.Sprintf("[L%d] %s", len(a.links), label)) + tail
	})
}

var lineRange = regexp.MustCompile(`^L([1-9][0-9]*)(?:-L([1-9][0-9]*))?$`)

func (a *App) followCode(repo, kind string, parts []string, anchor string) error {
	// A branch name can itself contain slashes. Only retry a missing ref,
	// never an authentication error or a failed write.
	limit := len(parts)
	if kind == "blob" {
		limit--
	}
	var err error
	for split := 1; split <= min(limit, 8); split++ {
		ref, name := strings.Join(parts[:split], "/"), strings.Join(parts[split:], "/")
		if kind == "tree" {
			err = a.enter(repo, ref, name)
		} else {
			r := row{Kind: "file", Repo: repo, Path: name, Ref: ref, Name: path.Base(name)}
			var data []byte
			data, err = a.source(r)
			if err == nil {
				if !readable(data) {
					return errors.New("binary file · cannot display in terminal")
				}
				a.focus(repoTab{repo: repo, kind: "file"})
				a.rows = []row{r}
				a.repoNav()
				a.print("  %s / %s  [%s]\n", clean(repo), clean(name), clean(ref))
				if m := lineRange.FindStringSubmatch(anchor); m != nil {
					first, e := strconv.Atoi(m[1])
					if e != nil {
						return errors.New("invalid line number")
					}
					last := first
					if m[2] != "" {
						last, _ = strconv.Atoi(m[2])
					}
					lines := strings.Split(console.Safe(string(data)), "\n")
					for i := max(1, first-3); i <= len(lines) && (i <= last || i-last <= 3); i++ {
						mark := " "
						if i >= first && i <= last {
							mark = "›"
						}
						a.print(" %s %4d  %s\n", mark, i, a.highlight(lines[i-1]))
					}
					return nil
				}
				mode := "cat"
				switch strings.ToLower(path.Ext(name)) {
				case ".md", ".markdown", ".mdown":
					mode = "md"
				}
				return a.renderFile(r, data, mode)
			}
		}
		if err == nil || !(strings.HasPrefix(err.Error(), "GitHub 404") || strings.HasPrefix(err.Error(), "GitHub 422")) {
			break
		}
	}
	return err
}

func markdownBase(r row) string {
	ref := r.Ref
	if ref == "" {
		ref = "HEAD"
	}
	return "https://github.com/" + r.Repo + "/blob/" + esc(ref) + "/" + escPath(path.Clean(r.Path))
}
