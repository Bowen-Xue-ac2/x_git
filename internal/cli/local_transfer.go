package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (s branchState) ready() error {
	switch {
	case s.Branch == "" || s.Branch == "(detached)" || s.Head == "(initial)" || s.Head == "":
		return errors.New("select a branch with a commit first")
	case s.Tracked+s.Untracked > 0:
		return errors.New("working tree has changes · commit or stash first")
	}
	return nil
}
func (s branchState) direction() (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	switch {
	case !s.Compared:
		return "", errors.New("no usable upstream · set a tracking branch in Git first")
	case s.Ahead > 0 && s.Behind > 0:
		return "", errors.New("branches diverged · reconcile manually")
	case s.Ahead > 0:
		return "push", nil
	case s.Behind > 0:
		return "fast-forward", nil
	default:
		return "up to date", nil
	}
}

func (a *App) syncLocal(c checkout, key string, apply bool) error {
	s, err := a.branchStatus(c)
	if err != nil {
		return err
	}
	direction, err := s.direction()
	if err != nil {
		return err
	}
	git := func(args ...string) (string, error) { return gitAt(a.ctx, c.Path, args...) }
	out, err := git("for-each-ref", "--format=%(upstream:remotename)%00%(upstream:remoteref)%00%(upstream)", "refs/heads/"+s.Branch)
	fields := strings.Split(out, "\x00")
	if err != nil || len(fields) != 3 {
		return errors.New("cannot resolve upstream")
	}
	remote, ref, tracking := fields[0], fields[1], fields[2]
	if remote == "" || remote == "." || strings.HasPrefix(remote, "-") || !strings.HasPrefix(ref, "refs/heads/") || !strings.HasPrefix(tracking, "refs/remotes/"+remote+"/") {
		return errors.New("a standard remote tracking branch is required")
	}
	fetch, e := git("remote", "get-url", "--all", remote)
	push, f := git("remote", "get-url", "--push", "--all", remote)
	if e != nil || f != nil || fetch == "" || strings.Contains(fetch, "\n") || fetch != push {
		return errors.New("multiple or different fetch/push destinations · use Git directly")
	}
	if validRepo(key) && !strings.EqualFold(key, githubSlug(fetch)) {
		return errors.New("branch tracks another remote · check local status and choose by local number")
	}
	a.print("  %s · %s ↔ %s · %s (cached)\n", clean(c.Path), clean(s.Branch), clean(s.Upstream), direction)
	if !apply {
		a.printHint("Add --apply to fetch and sync this branch only if fast-forward is possible")
		return nil
	}
	before, err := git("rev-parse", "--verify", tracking)
	if err != nil {
		return err
	}
	if _, err = git("fetch", "--no-tags", "--no-prune", "--no-recurse-submodules", "--refmap=", remote, ref); err != nil {
		return err
	}
	after, err := git("rev-parse", "--verify", "FETCH_HEAD")
	if err != nil {
		return err
	}
	if _, err = git("merge-base", "--is-ancestor", before, after); err != nil {
		return errors.New("upstream history changed · inspect manually")
	}
	if _, err = git("update-ref", tracking, after, before); err != nil {
		return err
	}
	current, err := a.branchStatus(c)
	if err != nil {
		return err
	}
	if current.Head != s.Head || current.Branch != s.Branch || current.Upstream != s.Upstream {
		return errors.New("checkout changed during fetch")
	}
	direction, err = current.direction()
	if err != nil {
		return err
	}
	switch direction {
	case "fast-forward":
		_, err = git("merge", "--ff-only", "--no-autostash", after)
	case "push":
		_, err = git("push", "--no-follow-tags", "--recurse-submodules=no", remote, current.Head+":"+ref)
	}
	if err != nil {
		return err
	}
	a.client.Clear()
	a.print("  Fetched %s · %s\n", clean(s.Upstream), direction)
	return a.localStatus(c)
}

func (a *App) publishLocal(c checkout, name string, apply bool, cs []checkout) error {
	if len(c.Remotes) != 0 {
		return errors.New("publish requires a repository without remotes")
	}
	if !validRepo("user/"+name) || strings.HasSuffix(name, ".git") || len(name) > 100 {
		return errors.New("choose a repository name without an owner")
	}
	s, err := a.branchStatus(c)
	if err != nil {
		return err
	}
	if err = s.ready(); err != nil {
		return err
	}
	var viewer struct{ Login string }
	if a.client.Token == "" {
		return errors.New("login required to publish")
	}
	if err = a.client.Get(a.ctx, "/user", &viewer); err != nil {
		return err
	}
	repo := viewer.Login + "/" + name
	if !validRepo(repo) {
		return errors.New("invalid GitHub account")
	}
	a.print("  %s · publish %s and its history to private %s\n", clean(c.Path), clean(s.Branch), repo)
	if !apply {
		a.printHint("Review committed history before adding --apply")
		return nil
	}
	var created struct {
		FullName string `json:"full_name"`
		Private  bool
	}
	if err = a.client.Do(a.ctx, "POST", "/user/repos", map[string]any{"name": name, "private": true, "auto_init": false}, &created); err != nil {
		return err
	}
	if !created.Private || !strings.EqualFold(repo, created.FullName) {
		return errors.New("unexpected GitHub response · check repository settings, nothing pushed")
	}
	dest := "https://github.com/" + repo + ".git"
	if _, err = gitAt(a.ctx, c.Path, "remote", "add", "origin", dest); err != nil {
		return fmt.Errorf("created private %s, could not add origin: %w", repo, err)
	}
	c.Remotes = []localRemote{{"origin", repo}}
	for i := range cs {
		if cs[i].Path == c.Path {
			cs[i] = c
		}
	}
	if err = a.saveCheckouts(cs); err != nil {
		return fmt.Errorf("created %s and added origin · rescan before pushing: %w", repo, err)
	}
	target, err := gitAt(a.ctx, c.Path, "remote", "get-url", "--push", "--all", "origin")
	now, e := a.branchStatus(c)
	if err != nil || target != dest || e != nil || now != s {
		return fmt.Errorf("created %s · origin or branch changed, nothing pushed", repo)
	}
	branch := "refs/heads/" + s.Branch
	if _, err = gitAt(a.ctx, c.Path, "push", "--no-follow-tags", "--recurse-submodules=no", "-u", "origin", branch+":"+branch); err != nil {
		return fmt.Errorf("created private %s and added origin · check push before retrying: %w", repo, err)
	}
	return a.localStatus(c)
}

func (a *App) localBundle(c checkout, dest string) error {
	abs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(abs); !os.IsNotExist(err) {
		return errors.New("choose a new bundle file")
	}
	// Create beside the target and link atomically so an existing file can never be replaced.
	dir, err := os.MkdirTemp(filepath.Dir(abs), ".x-git-bundle-*")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	tmp := filepath.Join(dir, "history.bundle")
	defer os.Remove(tmp)
	if _, err = gitAt(a.ctx, c.Path, "bundle", "create", tmp, "--branches", "--tags", "HEAD"); err != nil {
		return err
	}
	if _, err = gitAt(a.ctx, c.Path, "bundle", "verify", tmp); err != nil {
		return err
	}
	if err = installBundle(tmp, abs); err != nil {
		return err
	}
	a.print("  Verified %s · branches, tags and HEAD · uncommitted changes excluded\n", clean(abs))
	return nil
}

func installBundle(src, dest string) error {
	if err := os.Link(src, dest); err == nil || os.IsExist(err) {
		return err
	}
	// Removable drives may lack hard links. Still never overwrite a file.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(dest)
	}
	return err
}
