package cli

import (
	"bytes"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_work/drafts"
	"testing"
)

func TestReopenRepoDraft(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var out bytes.Buffer
	a := &App{Streams: console.Streams{Out: &out}, user: "test", here: location{Repo: "owner/demo", Ref: "main", SHA: "abc"}}
	x := &change{Old: []byte("before"), Data: []byte("before"), Mode: "100644", Staged: true}
	s, err := drafts.Local()
	if err != nil {
		t.Fatal(err)
	}
	d, err := a.snapshot("blog.md", x)
	if err != nil {
		t.Fatal(err)
	}
	d.Body = []byte("updated content")
	if err = s.Save(d); err != nil {
		t.Fatal(err)
	}
	cmd := []string{"recover", d.ID}
	a.here.SHA = "def"
	if a.run(cmd) == nil {
		t.Fatal("wrong base")
	}
	a.here.SHA = "abc"
	a.user = "other"
	if a.run(cmd) == nil {
		t.Fatal("wrong account")
	}
	a.user = "test"
	if err = a.run(cmd); err != nil {
		t.Fatal(err)
	}
	if got := a.changes["blog.md"]; got == nil || string(got.Data) != "updated content" || got.Staged {
		t.Fatal("missing edited file")
	}
	if err = a.run([]string{"add", "."}); err != nil {
		t.Fatal(err)
	}
	if err = a.run([]string{"commit", "-m", "new post"}); err != nil {
		t.Fatal(err)
	}
	b := &App{Streams: a.Streams, user: a.user, here: a.here}
	if err = b.run([]string{"recover", a.draftID}); err != nil || b.pending != "new post" || !b.changes["blog.md"].Staged {
		t.Fatal("missing stage", err)
	}
}
