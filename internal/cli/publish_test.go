package cli

import (
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPublishGates(t *testing.T) {
	for _, scenario := range []string{"moved", "unverified", "ok"} {
		t.Run(scenario, func(t *testing.T) {
			a := &App{Streams: console.Streams{Out: io.Discard}, ctx: t.Context(), client: hub.New("test"), here: location{Repo: "demo/project", Ref: "main", Tree: "base", SHA: "old"}, pending: "example", changes: map[string]*change{"a.txt": {Staged: true, Mode: "100644", Data: []byte("edit")}}}
			var calls []string
			a.client.HTTP.Transport = transport(func(r *http.Request) (*http.Response, error) {
				target := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/repos/demo/project/git/")
				calls = append(calls, target)
				var reply string
				switch target {
				case "GET ref/heads/main":
					reply = `{"object":{"sha":"old"}}`
					if scenario == "moved" {
						reply = `{"object":{"sha":"other"}}`
					}
				case "POST blobs":
					reply = `{"sha":"content"}`
				case "POST trees":
					reply = `{"sha":"tree"}`
				case "POST commits":
					reply = `{"sha":"next","verification":{"verified":true}}`
					if scenario == "unverified" {
						reply = `{"sha":"next","verification":{"verified":false}}`
					}
				case "PATCH refs/heads/main":
					b, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(b), `"force":false`) {
						t.Fatal("force flag")
					}
					reply = `{"object":{"sha":"next"}}`
				default:
					t.Fatal(target)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})
			err := a.sendCommit("main", []string{"a.txt"}, func(k string) string { return "sample" }, func(_, _, payload string) ([]byte, error) {
				if !strings.Contains(payload, "parent old\n") || !strings.HasSuffix(payload, "Signed-off-by: sample <sample>\n") {
					t.Fatal(payload)
				}
				return []byte("mock signature"), nil
			})
			if len(calls) != map[string]int{"moved": 1, "unverified": 4, "ok": 5}[scenario] {
				t.Fatal(calls)
			}
			if scenario == "ok" {
				if err != nil || len(a.changes) != 0 || a.here.SHA != "next" {
					t.Fatal(err)
				}
			} else if err == nil || len(a.changes) != 1 {
				t.Fatal("discarded draft")
			}
		})
	}
}
