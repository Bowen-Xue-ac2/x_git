package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
)

func testClient(t *testing.T, fn func(*http.Request) string) (*App, *bytes.Buffer) {
	var buf bytes.Buffer
	a := &App{Streams: console.Streams{Out: &buf, Err: &buf}, ctx: t.Context(), client: hub.New("test")}
	a.client.HTTP.Transport = transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fn(r)))}, nil
	})
	return a, &buf
}
func TestSessionOwnership(t *testing.T) {
	for _, tc := range []struct {
		initial, op, writes string
		fail                bool
	}{
		{"Shutdown", "ssh", "/start/stop", false}, {"Shutdown", "ssh", "/start/stop", true}, {"Available", "ssh", "", false}, {"Available", "ssh", "", true}, {"Shutdown", "stop", "", false}, {"Available", "start", "", false}, {"Shutdown", "start", "/start", false}, {"Available", "stop", "/stop", false}, {"Starting", "ssh", "", true},
	} {
		state := tc.initial
		var writes string
		a, _ := testClient(t, func(r *http.Request) string {
			const endpoint = "/user/codespaces/demo-x"
			if r.Method == "GET" && r.URL.Path == endpoint {
				return fmt.Sprintf(`{"id":7,"name":"demo-x","state":"%s"}`, state)
			}
			action := strings.TrimPrefix(r.URL.Path, endpoint)
			if r.Method != "POST" {
				t.Fatal(r.Method)
			}
			switch action {
			case "/start":
				state = "Available"
			case "/stop":
				state = "Shutdown"
			default:
				t.Fatal(action)
			}
			writes += action
			return "{}"
		})
		called := false
		err := a.manageCS(context.Background(), row{Kind: "cs", ID: "7", Name: "demo-x"}, tc.op, func() error {
			called = true
			if state != "Available" {
				t.Fatal("not ready")
			}
			if tc.fail {
				return errors.New("SSH disconnected")
			}
			return nil
		})
		if (err != nil) != tc.fail || writes != tc.writes || called != (tc.op == "ssh" && tc.initial != "Starting") {
			t.Fatalf("%+v %s %v", tc, writes, err)
		}
	}
}
func TestHomePullRows(t *testing.T) {
	out, err := demo(t, "pr\ncd 01\npr 1\npr 01\npr #7\nci 01\nq")
	if err != nil || strings.Count(out, "Comment 01") != 4 || !strings.Contains(out, "unit tests") || strings.Index(out, "Code comment") > strings.Index(out, "Comment 01") {
		t.Fatal(err, out)
	}
	a := App{rows: []row{{Kind: "pr", Repo: "a/b", Number: 3}, {Kind: "pr", Repo: "a/c", Number: 3}}}
	if _, err = a.numbered("pr", "#3"); err == nil || !strings.Contains(err.Error(), "open 02 (a/c)") {
		t.Fatal(err)
	}
	a.here.Repo = "a/d"
	r, err := a.numbered("pr", "1")
	if err != nil || r.Number != 1 || r.Repo != "a/d" {
		t.Fatal(r)
	}
}
func TestReaderSafetyAndPreviews(t *testing.T) {
	a, b := testClient(t, func(r *http.Request) string { t.Fatal("preview did network IO"); return "" })
	a.markdown("# Overview\n- [x] Done\n**hello**\n\x1b[2J\u202eabc")
	if strings.ContainsAny(b.String(), "\x1b\u202e") || !strings.Contains(b.String(), "☑ Done") {
		t.Fatal(b.String())
	}
	a.rows = []row{{Kind: "pr", Number: 5, Repo: "a/b"}, {Kind: "cs", Name: "demo-x"}}
	for _, s := range []string{"cs ssh 02", "cs start 02", "cs stop 02", "draft 1", "ready 1", "review request 1 @demo", "ci rerun 1 42", "label 1 design", "unlabel 1 design"} {
		if err := a.run(strings.Fields(s)); err != nil {
			t.Fatal(s, err)
		}
	}
}
func TestPRActions(t *testing.T) {
	writes := 0
	a, _ := testClient(t, func(r *http.Request) string {
		path := r.URL.Path
		if r.Method == "GET" {
			switch path {
			case "/repos/a/b/pulls/7":
				return `{"node_id":"P7","state":"open","draft":false,"head":{"sha":"tip"}}`
			case "/repos/a/b/commits/tip/check-runs":
				return `{"check_runs":[{"id":42,"status":"completed"}]}`
			}
			t.Fatal(path)
		}
		writes++
		switch path {
		case "/graphql":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "convertPullRequestToDraft") || !strings.Contains(string(body), "P7") {
				t.Fatal(string(body))
			}
			return `{"data":{"change":{"pullRequest":{"id":"P7","isDraft":true}}}}`
		case "/repos/a/b/pulls/7/requested_reviewers", "/repos/a/b/check-runs/42/rerequest":
			if r.Method != "POST" {
				t.Fatal(r.Method)
			}
		case "/repos/a/b/issues/7/labels/design":
			if r.Method != "DELETE" {
				t.Fatal(r.Method)
			}
		default:
			t.Fatal(path)
		}
		return "{}"
	})
	a.rows = []row{{Kind: "pr", Repo: "a/b", Number: 7}}
	for _, s := range []string{"draft 01", "ready 01", "review request 01 @demo", "ci rerun 01 42", "unlabel 1 design"} {
		if err := a.run(strings.Fields(s + " --apply")); err != nil {
			t.Fatal(s, err)
		}
	}
	if err := a.run(strings.Fields("ci rerun 1 43 --apply")); err == nil || writes != 4 {
		t.Fatal(err, writes)
	}
}
