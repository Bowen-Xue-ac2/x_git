package cli

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

func TestHelpCoversCommands(t *testing.T) {
	out, err := demo(t, "", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("color in redirected help")
	}
	examples := map[string]bool{}
	for _, g := range manual {
		for _, e := range g.examples {
			words, err := console.Split(e.command)
			if err != nil || len(words) == 0 || e.description == "" || !strings.Contains(out, e.command) {
				t.Fatalf("bad or missing example %q", e.command)
			}
			examples[words[0]] = true
		}
	}
	app := App{}
	for _, hint := range app.hints(nil) {
		if !examples[hint.Text] {
			t.Errorf("no example for %q", hint.Text)
		}
	}
	for _, alias := range []string{"q", "quit", "quit!", "?", "/", "..", "01"} {
		if !examples[alias] {
			t.Errorf("missing alias %q", alias)
		}
	}
	for _, sub := range []string{"repo org", "repo open", "repo fork", "search commit", "issue new", "pr checks", "pr diff", "review request", "ci rerun", "cs ssh", "cs delete", "actions logs", "release assets", "push docs/guide --apply"} {
		if !strings.Contains(out, sub) {
			t.Errorf("no example for %q", sub)
		}
	}
	t.Logf("%d commands and aliases across %d groups", len(examples), len(manual))
}

func TestHelpWithoutProfile(t *testing.T) {
	// Even an unreadable account configuration must not block the guide.
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, dir)
	}
	root, err := os.UserConfigDir()
	if err != nil || !strings.HasPrefix(root, dir) {
		t.Skip("cannot isolate user config")
	}
	if err = os.MkdirAll(filepath.Join(root, "x_git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "x_git", "accounts.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"--help cs ssh", "help cs ssh", "cs ssh --help", "-h cs ssh", "? cs ssh", "--no-color --help cs ssh"} {
		var b bytes.Buffer
		cmd := Command(console.Streams{Out: &b, Err: &b, Color: true})
		cmd.SetArgs(strings.Fields(line))
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(line, err)
		}
		text := b.String()
		if !strings.Contains(text, "cs ssh 01 --apply") || strings.Contains(text, "cs delete") || strings.Contains(text, "reply 01") {
			t.Fatalf("wrong topic for %s\n%s", line, text)
		}
		if strings.Contains(line, "--no-color") && strings.Contains(text, "\x1b") {
			t.Fatal("ignored --no-color")
		}
	}
}

func TestPromptHelpRetainsSelection(t *testing.T) {
	out, err := demo(t, "pr\nhelp pr\nread 01\nci 01\ncs\n? cs ssh\ncs status 01\ncs ssh 01\nq")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, s := range []string{"pr #3", "ci rerun 01", "demo/terminal#7", "unit tests", "cs ssh 01 --apply", "sample  Shutdown", "Preview only"} {
		if !strings.Contains(out, s) {
			t.Fatal(s, out)
		}
	}
	if _, err = demo(t, "help nonexisting"); err == nil {
		t.Fatal("expected unknown topic error")
	}
}

func TestHelpDoesNotRunActions(t *testing.T) {
	a, b := testClient(t, func(r *http.Request) string { t.Fatal("help sent a request"); return "" })
	a.width = 80
	for _, line := range []string{"cs start --help", "push -h", "repo new --help", "help ci rerun", "help draft", "? label"} {
		b.Reset()
		if err := a.run(strings.Fields(line)); err != nil || !strings.Contains(b.String(), "Command examples") {
			t.Fatal(line, err, b.String())
		}
	}
}
