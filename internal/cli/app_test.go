package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	"io"
	"net/http"
	"strings"
	"testing"
)

func demo(t *testing.T, input string, args ...string) (string, error) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var b bytes.Buffer
	cmd := Command(console.Streams{In: strings.NewReader(input), Out: &b, Err: &b})
	cmd.SetArgs(append([]string{"--demo"}, args...))
	e := cmd.ExecuteContext(t.Context())
	return b.String(), e
}
func TestHomeAndNavigation(t *testing.T) {
	out, e := demo(t, "home\n1\ncd src\npwd\ncat 1\ncd ..\ngrep main\n1\ninbox\n1\ncs\n1\nq")
	if e != nil {
		t.Fatal(e, out)
	}
	for _, s := range []string{version, "active days", "Commits", "Reviews", "PINNED", "~/demo/terminal/src", "func main", "Sounds good", "Shutdown"} {
		if !strings.Contains(out, s) {
			t.Fatal(s, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("color in pipe")
	}
}
func TestProfile(t *testing.T) {
	out, e := demo(t, "", "--json", "profile")
	if e != nil {
		t.Fatal(e)
	}
	var p hub.Profile
	if json.Unmarshal([]byte(out), &p) != nil || p.Activity == nil || len(p.Activity.Calendar.Weeks) != 53 {
		t.Fatal("missing calendar")
	}
	for _, width := range []int{31, 76, 80, 124} {
		var b bytes.Buffer
		a := App{width: width, Streams: console.Streams{Out: &b, Color: true, TrueColor: true}}
		a.charts(*p.Activity)
		if width == 80 && !strings.Contains(b.String(), "ACTIVITY RADAR") {
			t.Fatal("expected compact side-by-side layout")
		}
		if !strings.Contains(b.String(), "\x1b[") || strings.Contains(b.String(), "NaN") {
			t.Fatal("chart rendering")
		}
		b.Reset()
		a.charts(hub.Activity{})
		if !strings.Contains(b.String(), "No classified") {
			t.Fatal("zero activity")
		}
	}
}
func TestDraftIsolation(t *testing.T) {
	out, e := demo(t, "repo\n1\ntouch extra.go\nadd .\ncommit -m hello\nstatus\ndiscard extra.go\nmkdir docs\nstatus\ndiscard docs/.gitkeep\nq")
	if e != nil || !strings.Contains(out, "staged") || !strings.Contains(out, "docs/.gitkeep") {
		t.Fatal(e, out)
	}
	for _, s := range []string{"exit", "cd /", "branch main", "cd -", "repo open demo/terminal"} {
		_, e = demo(t, "repo open demo/terminal\ncd src\ntouch a\n"+s)
		if s != "cd -" && e == nil {
			t.Fatal("lost draft", s)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPreviewNoWrites(t *testing.T) {
	var b bytes.Buffer
	a := App{Streams: console.Streams{Out: &b}, ctx: context.Background(), client: hub.New("test"), here: location{Repo: "me/test", Ref: "main"}, rows: []row{{Kind: "notice", ID: "55", Path: "Issue", Number: 42, Repo: "me/test"}}}
	var calls int
	a.client.HTTP.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "PATCH" || r.URL.Path != "/notifications/threads/55" {
			t.Fatal(r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	for _, s := range []string{"read 1", "reply 1 testing", "done 1", "star", "cs new", "issue new title", "repo new example"} {
		if e := a.run(strings.Fields(s)); e != nil {
			t.Fatal(e)
		}
	}
	if calls != 0 {
		t.Fatal("preview performed writes")
	}
	if e := a.run([]string{"read", "1", "--apply"}); e != nil || calls != 1 {
		t.Fatal(e)
	}
	if len(a.rows) > 0 {
		t.Fatal("stale list after write")
	}
}
func TestOfflineNoWrite(t *testing.T) {
	if _, e := demo(t, "inbox\nread 1 --apply"); e == nil {
		t.Fatal("demo attempted mutation")
	}
	if _, e := demo(t, "repo\n1\ncd src\ncat 1\nbranch main\ncat 1"); e == nil {
		t.Fatal("directory used as file")
	}
}
