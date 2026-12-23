package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fakePins struct {
	login                string
	pins                 []profilePin
	views, saves, checks int
	browserErr           error
}

func (f *fakePins) app(t *testing.T, root string) *App {
	a, _ := testClient(t, func(r *http.Request) string {
		if r.URL.Path == "/graphql" && r.Method == "POST" {
			f.views++
			data, _ := json.Marshal(f.pins)
			return fmt.Sprintf(`{"data":{"viewer":{"login":%q,"viewerCanChangePinnedItems":true,"pinnedItemsRemaining":%d,"pinnedItems":{"totalCount":%d,"nodes":%s}}}}`, f.login, 6-len(f.pins), len(f.pins), data)
		}
		if r.URL.Path == "/repos/demo/new" && r.Method == "GET" {
			return `{"full_name":"demo/new","visibility":"public","id":99}`
		}
		if r.URL.Path == "/repos/demo/private" && r.Method == "GET" {
			return `{"full_name":"demo/private","visibility":"private","id":98}`
		}
		t.Fatalf("unexpected remote call %s %s", r.Method, r.URL.Path)
		return ""
	})
	a.cfgFile = filepath.Join(root, "accounts.json")
	a.cfg.Pins = map[string][]string{"demo": {"demo/local"}}
	a.user = f.login
	a.pinBrowser = func(p pinPlan, write bool) error {
		if !slices.Equal(p.Before, f.pins) || p.Login != f.login {
			t.Fatal("stale browser write")
		}
		if write {
			f.saves++
			if f.browserErr != nil {
				return f.browserErr
			}
			f.pins = slices.Clone(p.After)
		} else {
			f.checks++
		}
		return nil
	}
	return a
}
func runPinCommands(t *testing.T, a *App, lines ...string) {
	t.Helper()
	for _, s := range lines {
		if err := a.run(strings.Fields(s)); err != nil {
			t.Fatal(s, err)
		}
	}
}
func TestSyncPinsAcrossSessions(t *testing.T) {
	dir := t.TempDir()
	f := fakePins{login: "demo", pins: []profilePin{{"demo/one", 1}, {"demo/two", 2}, {"demo/three", 3}, {"demo/four", 4}}}
	a := f.app(t, dir)
	runPinCommands(t, a, "sync", "unpin 02", "unpin 03", "unpin 01", "pin demo/new", "sync", "sync --check")
	if f.saves != 0 || f.checks != 1 || len(a.rows) != 2 || a.rows[0].Name != "demo/four" {
		t.Fatal(f, a.rows)
	}
	b := f.app(t, dir)
	runPinCommands(t, b, "sync --apply", "sync --apply")
	if f.saves != 1 || !slices.Equal(f.pins, []profilePin{{"demo/four", 4}, {"demo/new", 99}}) {
		t.Fatal(f)
	}
	if _, err := os.Stat(b.planPath("demo")); !os.IsNotExist(err) {
		t.Fatal("pending edits retained")
	}
	if _, err := os.Stat(b.cfgFile); !os.IsNotExist(err) {
		t.Fatal("account config changed")
	}
	runPinCommands(t, b, "unpin 02 --apply", "pin demo/new --apply")
	if f.saves != 3 || len(b.rows) != 2 || b.rows[1].Name != "demo/new" {
		t.Fatal(f)
	}
}
func TestPinConflictAndIdentity(t *testing.T) {
	d := t.TempDir()
	f := fakePins{login: "demo", pins: []profilePin{{"demo/one", 1}}}
	a := f.app(t, d)
	runPinCommands(t, a, "sync", "unpin 01")
	if a.run(strings.Fields("pin demo/new --apply")) == nil {
		t.Fatal("combined unrelated pending work")
	}
	f.login = "other"
	runPinCommands(t, a, "sync --apply")
	f.login = "demo"
	f.pins = append(f.pins, profilePin{"demo/else", 55})
	if a.run(strings.Fields("sync --apply")) == nil {
		t.Fatal("stale edit applied")
	}
	runPinCommands(t, a, "sync --discard")
	if f.saves != 0 || len(a.rows) != 2 {
		t.Fatal(f)
	}
	if a.run(strings.Fields("pin demo/private")) == nil {
		t.Fatal("private repo accepted")
	}
	f.browserErr = errors.New("wrong browser account")
	if a.run(strings.Fields("unpin 01 --apply")) == nil {
		t.Fatal("failed write reported success")
	}
	if _, err := os.Stat(a.planPath("demo")); err != nil {
		t.Fatal("pending edits lost", err)
	}
}
func TestPinUndoAndLimit(t *testing.T) {
	f := fakePins{login: "demo", pins: []profilePin{{"a/a", 1}, {"a/b", 2}, {"a/c", 3}, {"a/d", 4}, {"a/e", 5}, {"a/f", 6}}}
	a := f.app(t, t.TempDir())
	if a.run(strings.Fields("pin demo/new")) == nil {
		t.Fatal("permitted seventh pin")
	}
	runPinCommands(t, a, "sync", "unpin 02", "pin a/b", "sync --apply")
	if f.saves != 0 || a.rows[1].Name != "a/b" {
		t.Fatal("undo reordered pins")
	}
	f.pins = []profilePin{{}}
	if a.run([]string{"sync"}) == nil {
		t.Fatal("unknown item not protected")
	}
}
func TestProfileAndFavoritesSeparate(t *testing.T) {
	out, err := demo(t, "pin demo/local --local\nhome\nunpin 02 --local\nsync\nunpin 01\nsync\nq")
	if err != nil || !strings.Contains(out, "GITHUB PINNED") || !strings.Contains(out, "LOCAL FAVORITES") || !strings.Contains(out, "0/6 selected") {
		t.Fatal(out, err)
	}
	if _, err := demo(t, "sync\nunpin 01 --apply"); err == nil {
		t.Fatal("demo should reject browser writes")
	}
}
