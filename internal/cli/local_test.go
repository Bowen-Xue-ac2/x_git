package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func offlineGit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "empty.gitconfig"))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	return root
}
func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitAt(t.Context(), dir, args...)
	if err != nil {
		t.Fatal(args, err)
	}
	return out
}
func recordCommit(t *testing.T, dir, title string) {
	t.Helper()
	testGit(t, dir, "-c", "user.email=test@example.invalid", "-c", "user.name=test", "commit", "--allow-empty", "-m", title)
}
func TestLocalIndex(t *testing.T) {
	root := offlineGit(t)
	p := filepath.Join(root, "a folder", "one")
	testGit(t, root, "init", "-b", "main", p)
	testGit(t, p, "remote", "add", "origin", "https://alice:private-text@github.com/Example/One.git")
	testGit(t, p, "remote", "add", "upstream", "git@github.com:Other/One.git")
	testGit(t, root, "init", filepath.Join(root, ".hidden", "nested"))
	testGit(t, root, "init", filepath.Join(p, "too-deep"))
	a, out := testClient(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/repos/Other/One":
			return `{"default_branch":"main"}`
		case "/repos/Other/One/commits/main":
			return `{"sha":"abc","commit":{"tree":{"sha":"def"}}}`
		case "/repos/Other/One/git/trees/def":
			return `{"tree":[]}`
		}
		t.Fatal(r.URL)
		return ""
	})
	a.cfgFile = filepath.Join(root, "settings", "accounts.json")
	a.width = 120
	for _, args := range [][]string{{"local", "scan", root}, {"local", "scan", p}, {"cd", "01"}, {"local", "gh", "upstream"}, {"local", "here"}, {"refresh"}} {
		if err := a.run(args); err != nil {
			t.Fatal(args, err)
		}
	}
	data, err := os.ReadFile(a.indexPath())
	if err != nil || strings.Contains(out.String()+string(data), "private-text") || a.localPath != p {
		t.Fatal("index or selection invalid", err)
	}
	cs, err := a.checkouts()
	if err != nil || len(cs) != 2 || !cs[0].matches("example/ONE") || !cs[0].matches("Other/One") {
		t.Fatal("mapping failed", err)
	}
	cs = append(cs, cs[0])
	if _, err = a.resolveLocal(cs, "example/one"); err == nil {
		t.Fatal("ambiguous mapping")
	}
	testGit(t, p, "remote", "remove", "origin")
	if err = a.local([]string{"status", "01"}); err == nil {
		t.Fatal("stale remote")
	}
	a.demo = true
	if err = a.local([]string{"scan", root}); err == nil {
		t.Fatal("demo accessed local disk")
	}
}

func TestLocalSlugAndStatus(t *testing.T) {
	for raw, want := range map[string]string{
		"https://GITHUB.com/a/b.git/": "a/b", "ssh://git@github.com/a/b.git": "a/b", "git@github.com:x/y": "x/y",
		"https://github.com.evil.test/x/y": "", "https://github.com@evil.test/x/y": "", "https://github.com/a/..": "", "https://github.com/a/b/c": "", "https://gitlab.com/a/b": "",
	} {
		if githubSlug(raw) != want {
			t.Error(raw)
		}
	}
	s := readBranch("# branch.head main\x00# branch.ab +2 -0\x002 R. ...\x00? oldname\x00? another\x00")
	if !s.Compared || s.Ahead != 2 || s.Tracked != 1 || s.Untracked != 1 {
		t.Fatal(s)
	}
	for _, s := range []branchState{{Branch: "(detached)", Head: "x", Compared: true}, {Branch: "main", Head: "x"}, {Branch: "main", Head: "(initial)"}} {
		if _, err := s.direction(); err == nil {
			t.Error("unsafe sync", s)
		}
	}
}

func TestLocalSyncAndBundle(t *testing.T) {
	root := offlineGit(t)
	bare, p, q := filepath.Join(root, "bare"), filepath.Join(root, "one"), filepath.Join(root, "two")
	testGit(t, root, "init", "--bare", "-b", "main", bare)
	testGit(t, root, "init", "-b", "main", p)
	recordCommit(t, p, "init")
	testGit(t, p, "remote", "add", "origin", bare)
	testGit(t, p, "push", "-u", "origin", "main")
	testGit(t, root, "clone", bare, q)
	a, _ := testClient(t, func(*http.Request) string { t.Fatal("unexpected API"); return "" })
	a.cfgFile = filepath.Join(root, "config", "accounts.json")
	run := func(args ...string) {
		t.Helper()
		if err := a.local(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("scan", p)
	testGit(t, p, "remote", "add", "upstream", "git@github.com:other/project.git")
	run("scan", p)
	if err := a.local([]string{"sync", "other/project", "--apply"}); err == nil || !strings.Contains(err.Error(), "another remote") {
		t.Fatal("wrong fork", err)
	}
	testGit(t, p, "remote", "set-url", "--push", "origin", q)
	if err := a.local([]string{"sync", "01", "--apply"}); err == nil || !strings.Contains(err.Error(), "destinations") {
		t.Fatal("asymmetric URLs", err)
	}
	testGit(t, p, "config", "--unset", "remote.origin.pushurl")
	recordCommit(t, q, "other machine")
	testGit(t, q, "push")
	head := func(dir string) string { return testGit(t, dir, "rev-parse", "HEAD") }
	run("sync", "01")
	if head(p) == head(q) || testGit(t, p, "rev-parse", "origin/main") != head(p) {
		t.Fatal("preview wrote state")
	}
	run("sync", "01", "--apply")
	if head(p) != head(q) {
		t.Fatal("pull failed")
	}
	recordCommit(t, p, "local")
	run("sync", "01", "--apply")
	if head(p) != head(bare) {
		t.Fatal("push failed")
	}
	if testGit(t, p, "rev-parse", "origin/main") != head(p) {
		t.Fatal("tracking ref not updated")
	}
	bundle := filepath.Join(root, "backup copy.bundle")
	run("bundle", "01", bundle)
	if err := a.local([]string{"bundle", "01", bundle}); err == nil {
		t.Fatal("bundle replaced")
	}
	testGit(t, root, "clone", bundle, "restored")
	if head(filepath.Join(root, "restored")) != head(p) {
		t.Fatal("restore failed")
	}
	testGit(t, q, "pull", "--ff-only")
	recordCommit(t, q, "remote change")
	testGit(t, q, "push")
	recordCommit(t, p, "divergence")
	prev := head(p)
	if err := a.local([]string{"sync", "01", "--apply"}); err == nil || !strings.Contains(err.Error(), "diverged") || prev != head(p) || head(bare) != head(q) {
		t.Fatal("diverged", err)
	}
	if err := os.WriteFile(filepath.Join(p, "new"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.local([]string{"sync", "01", "--apply"}); err == nil || !strings.Contains(err.Error(), "changes") {
		t.Fatal("dirty", err)
	}
}

func TestPrivatePublish(t *testing.T) {
	root := offlineGit(t)
	testGit(t, root, "init", "-b", "main")
	recordCommit(t, root, "first")
	posts := 0
	a, _ := testClient(t, func(r *http.Request) string {
		if r.Method == "GET" && r.URL.Path == "/user" {
			return `{"login":"example"}`
		}
		var body map[string]any
		if r.URL.Path != "/user/repos" || r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body["name"] != "notes" || body["private"] != true || body["auto_init"] != false {
			t.Fatal("invalid request")
		}
		posts++
		return `{"full_name":"example/notes","private":true}`
	})
	a.cfgFile = filepath.Join(t.TempDir(), "accounts.json")
	if err := a.local([]string{"scan", root}); err != nil {
		t.Fatal(err)
	}
	if err := a.local([]string{"publish", "01", "notes"}); err != nil || posts != 0 || testGit(t, root, "remote") != "" {
		t.Fatal("preview", err)
	}
	// HTTPS is disabled in these tests. A failed first push must leave a recoverable mapping.
	err := a.local([]string{"publish", "01", "notes", "--apply"})
	if err == nil || !strings.Contains(err.Error(), "check push") || posts != 1 {
		t.Fatal("partial publish", err)
	}
	cs, err := a.checkouts()
	if err != nil || !cs[0].matches("example/notes") {
		t.Fatal("lost mapping")
	}
	if err = a.local([]string{"publish", "01", "notes", "--apply"}); err == nil || posts != 1 {
		t.Fatal("duplicate publish")
	}
}
