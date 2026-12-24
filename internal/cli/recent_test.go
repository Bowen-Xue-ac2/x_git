package cli

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRecentDrillDown(t *testing.T) {
	out, err := demo(t, "act\nfilter type comment\nopen 1\nread 01\nact back\nfilter reset\nfilter sort asc\n1\nq")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, v := range []string{"Example", "read 1 · full conversation for demo/terminal#7", "Conversation", "1/2 events", "sort asc", "Add example"} {
		if !strings.Contains(out, v) {
			t.Fatalf("missing %s: %s", v, out)
		}
	}
}
func TestActivityPages(t *testing.T) {
	const event = `{"id":"%d","type":"%s","actor":{"login":"ME"},"repo":{"name":"team/app"},"org":{"login":"Team"},"created_at":"2026-12-%02dT12:00:00Z","payload":{"number":7,"action":"opened"}}`
	var calls atomic.Int32
	a, _ := testClient(t, func(r *http.Request) string {
		calls.Add(1)
		if r.Method != "GET" {
			t.Fatal(r.Method)
		}
		if r.URL.Path == "/user" {
			return `{"login":"me"}`
		}
		if r.URL.Path != "/users/me/events" || r.URL.Query().Get("per_page") != "100" {
			t.Fatal(r.URL)
		}
		if r.URL.Query().Get("page") == "1" {
			var batch []string
			for i := 1; i <= 100; i++ {
				batch = append(batch, fmt.Sprintf(event, i, "PushEvent", 10))
			}
			return "[" + strings.Join(batch, ",") + "]"
		}
		return "[" + fmt.Sprintf(event, 100, "PushEvent", 10) + "," + fmt.Sprintf(event, 101, "PullRequestEvent", 8) + "," + fmt.Sprintf(event, 102, "PullRequestReviewEvent", 9) + "," + `{"id":"103","actor":{"login":"someone"},"created_at":"2026-12-10T12:00:00Z"}]`
	})
	run := func(line string) {
		t.Helper()
		if err := a.run(strings.Fields(line)); err != nil {
			t.Fatal(line, err)
		}
	}
	run("activity")
	if len(a.timeline.events) != 102 || len(a.rows) != 20 || a.rows[0].ID != "1" {
		t.Fatal("pagination or actor filter")
	}
	run("next")
	run("act back")
	if a.rows[0].ID != "21" {
		t.Fatal("lost page")
	}
	run("prev")
	run("filter org team repo TEAM/app")
	run("filter type pr,review time 2026-12-07..2026-12-10 sort asc")
	if len(a.rows) != 2 || a.rows[0].ID != "101" || a.rows[0].Number != 7 || !a.rows[0].recent.PR {
		t.Fatal(a.rows)
	}
	run("filter sort desc")
	if a.rows[0].ID != "102" {
		t.Fatal("order")
	}
	if a.run(strings.Fields("filter type push time 2026-04-31")) == nil || a.timeline.filters["type"] != "pr,review" {
		t.Fatal("invalid filter changed state")
	}
	run("filter org other")
	if len(a.rows) > 0 {
		t.Fatal("stale selection")
	}
	run("filter org all")
	if len(a.rows) != 2 {
		t.Fatal("clearing one filter")
	}
	run("filter reset")
	if len(a.rows) != 20 || calls.Load() != 4 {
		t.Fatal("unexpected reload", calls.Load())
	}
	run("refresh")
	if calls.Load() != 8 {
		t.Fatal("refresh")
	}
}
func TestLocalCalendarFilter(t *testing.T) {
	now := time.Date(2026, 1, 3, 0, 15, 0, 0, time.FixedZone("UTC+8", 8*3600))
	start, end, err := dateWindow("7d", now)
	if err != nil || start != "2025-12-28" || end != "2026-01-03" {
		t.Fatal(start, end, err)
	}
	if _, _, err = dateWindow("2026-01-04..2026-01-03", now); err == nil {
		t.Fatal("reversed range")
	}
}

func TestStartupReturnsBeforeSlowProfile(t *testing.T) {
	release := make(chan struct{})
	a, out := testClient(t, func(*http.Request) string {
		select {
		case <-release:
		case <-time.After(3 * time.Second):
		}
		return `{"data":{"person":{"login":"me"}}}`
	})
	defer close(release)
	start := time.Now()
	if err := a.startup(); err != nil || !strings.Contains(out.String(), "Profile loading") || time.Since(start) > time.Second {
		t.Fatal(err, out.String())
	}
	t.Logf("prompt ready after %v with blocked profile", time.Since(start))
}

func TestActivityPagesOverlap(t *testing.T) {
	var count atomic.Int32
	ready := make(chan struct{})
	a, _ := testClient(t, func(r *http.Request) string {
		if r.URL.Path == "/user" {
			return `{"login":"me"}`
		}
		if count.Add(1) == 3 {
			close(ready)
		}
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			t.Error("pages did not overlap")
		}
		return "[]"
	})
	for range 2 {
		if err := a.run([]string{"act"}); err != nil {
			t.Fatal(err)
		}
	}
	if count.Load() != 3 {
		t.Fatal("repeat act refetched pages")
	}
}

func TestViewerSharedOnlyForOwnActivity(t *testing.T) {
	var lookups atomic.Int32
	a, _ := testClient(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/graphql":
			return `{"data":{"person":{"login":"me"}}}`
		case "/user":
			lookups.Add(1)
			return `{"login":"me"}`
		case "/users/me/events":
			return "[]"
		}
		t.Errorf("unexpected route %s", r.URL.Path)
		return "[]"
	})
	for _, u := range []string{"me", ""} {
		a.client.Clear()
		if _, e := a.client.Profile(a.ctx, u); e != nil {
			t.Fatal(e)
		}
		if _, e := a.client.Recent(a.ctx); e != nil {
			t.Fatal(e)
		}
		if lookups.Load() != 1 {
			t.Fatal("named profiles must not authenticate activity, viewer should avoid a redundant lookup")
		}
	}
	a.client.Clear()
	if _, e := a.client.Recent(a.ctx); e != nil || lookups.Load() != 2 {
		t.Fatal("refresh did not revalidate")
	}
}
