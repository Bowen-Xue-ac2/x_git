package cli

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestXNavRoundTrip(t *testing.T) {
	out, e := demo(t, "inbox\nopen 01\npwd\nrepo\npr\nopen 1\nissue\nopen 1\ncd repo\nissues closed\npulls\nrepo 1\nq")
	if e != nil {
		t.Fatal(e, out)
	}
	for _, v := range []string{"~/demo/terminal/issues/7", "demo/terminal · Pull requests · open", "demo/terminal · Issues · closed", "demo/terminal#7", "~/demo/terminal/ [main]"} {
		if !strings.Contains(out, v) {
			t.Fatal("missing", v, out)
		}
	}
}

func TestXNavAcrossRepos(t *testing.T) {
	var queries []string
	a, buf := testClient(t, func(r *http.Request) string {
		if r.Method != "GET" {
			t.Fatal("write", r.Method)
		}
		switch r.URL.Path {
		case "/repos/a/b/issues/3":
			return `{"title":"one","body":"See #8 and [two](https://github.com/other/name/pull/3) or https://example.com/."}`
		case "/repos/other/name/issues/3":
			return `{"title":"two","pull_request":{}}`
		case "/repos/other/name/pulls/3":
			return `{"head":{"sha":"abc"}}`
		case "/repos/other/name/pulls/3/comments":
			return "[]"
		case "/repos/other/name/issues/3/timeline":
			return `[{"event":"commented","id":789,"body":"see [doc](https://github.com/other/name/blob/main/doc.md)"}]`
		case "/repos/a/b/issues/3/timeline":
			return "[]"
		case "/search/issues":
			queries = append(queries, r.URL.RawQuery)
			return `{"items":[]}`
		case "/repos/other/name/pulls":
			return `[{"number":3,"title":"two"}]`
		case "/repos/other/name":
			return `{"default_branch":"main"}`
		case "/repos/other/name/commits/main":
			return `{"sha":"a","commit":{"tree":{"sha":"t"}}}`
		case "/repos/other/name/git/trees/t":
			return `{"tree":[]}`
		case "/repos/other/name/contents/doc.md":
			doc := "[guide](docs/a.md)"
			return fmt.Sprintf(`{"encoding":"base64","size":%d,"content":"%s"}`, len(doc), base64.StdEncoding.EncodeToString([]byte(doc)))
		default:
			t.Fatal(r.URL)
			return ""
		}
	})
	a.here = location{Repo: "a/b", Ref: "test", SHA: "source", Tree: "tree"}
	a.rows = []row{{Repo: "a/b", Kind: "issue", Number: 3}}
	run := func(cmd string) {
		t.Helper()
		if e := a.run(strings.Fields(cmd)); e != nil {
			t.Fatal(cmd, e)
		}
	}
	run("open 1")
	if len(a.links) != 2 || a.links[0].target != "a/b#8" {
		t.Fatal(a.links)
	}
	run("cd L2")
	if a.here.Repo != "" || a.repoName() != "other/name" || len(a.rows) != 1 || a.rows[0].Repo != "other/name" {
		t.Fatal("stale selection", a.here, a.tab, a.rows)
	}
	run("reply 1 preview")
	if !strings.Contains(buf.String(), "/repos/other/name/issues/3/comments") {
		t.Fatal("wrong write preview")
	}
	run("links")
	run("link 1")
	if len(a.links) != 1 || a.links[0].target != "https://github.com/other/name/blob/main/docs/a.md" {
		t.Fatal("relative", a.links)
	}
	run("https://github.com/other/name/pull/3#issuecomment-789")
	if !strings.Contains(buf.String(), "Linked comment") {
		t.Fatal("anchor")
	}
	run("issue closed")
	run("next")
	if len(queries) != 2 || !strings.Contains(queries[1], "page=2") || !strings.Contains(queries[1], "repo%3Aother%2Fname") || !strings.Contains(queries[1], "is%3Aclosed") {
		t.Fatal(queries)
	}
	run("pr")
	run("repo 1")
	if a.here.Tree != "t" || a.here.Repo != "other/name" || len(a.links) != 0 {
		t.Fatal(a.here)
	}
}

func TestXNavRejectsUnsafeRoutes(t *testing.T) {
	a, _ := testClient(t, func(r *http.Request) string { t.Fatal("unexpected request", r.URL); return "" })
	for _, s := range []string{"https://github.com.evil/a/b/issues/1", "https://github.com@external.invalid/a/b", "https://github.com/a/b/blob/main/../x", "https://github.com/a/b/issues/new", "http://github.com/a/b/pull/2", "file:///x", "L99"} {
		if e := a.run([]string{s}); e == nil {
			t.Fatal(s)
		}
	}
	a.changes = map[string]*change{"draft": {}}
	a.here.Repo = "old/repo"
	if e := a.run([]string{"a/b#1"}); e == nil {
		t.Fatal("lost edits")
	}
	if err := a.run([]string{"cd", "pr", "new", "main", "bad", "--apply"}); err == nil {
		t.Fatal("cd must be read-only")
	}
}

func TestXNavCDCompletion(t *testing.T) {
	a := &App{links: []pageLink{{"https://github.com/demo/terminal/issues/7", "task"}}, rows: []row{{Kind: "issue", Number: 7, Name: "task", Repo: "demo/terminal"}}}
	for _, tc := range []struct {
		head string
		want []string
	}{
		{"cd", []string{"repo", "pr", "issue", "L1", "01", "demo/terminal", "demo/terminal#7", ".."}},
		{"cd issue", []string{"#7", "01", "all"}}, {"cd repo", []string{"01", "demo/terminal"}},
	} {
		found := map[string]bool{}
		for _, h := range a.hints(strings.Fields(tc.head)) {
			found[h.Text] = true
		}
		for _, v := range tc.want {
			if !found[v] {
				t.Error(tc.head, v, found)
			}
		}
	}
	out, err := demo(t, "inbox\ncd repo 01\ncd issue\ncd 01\ncd L1\ncd repo\ncd pr\ncd pr 01\ncd repo\ncd main.go\nq")
	if err != nil || !strings.Contains(out, "PR  demo/terminal#7") || !strings.Contains(out, "func main()") {
		t.Fatal(err, out)
	}
}
func TestXNavFileAndInline(t *testing.T) {
	linked, err := demo(t, "issue demo/terminal\ncd 01\ncd L1\nq")
	if err != nil || !strings.Contains(linked, "›    3") {
		t.Fatal("issue object status or embedded link", err, linked)
	}
	out, e := demo(t, "open https://github.com/demo/terminal/tree/main/src\nhttps://github.com/demo/terminal/blob/main/src/main.go#L3\nrepo\nq")
	if e != nil || !strings.Contains(out, "›    3") {
		t.Fatal(e, out)
	}
	a, _ := testClient(t, func(*http.Request) string { t.Fatal("network"); return "" })
	a.here.Repo = "one/test"
	a.markdown("```\n#123\n```\n`#5` #6")
	if len(a.links) != 1 || a.links[0].target != "one/test#6" {
		t.Fatal(a.links)
	}
}
