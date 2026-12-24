package cli

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRecentDrillDown(t *testing.T) {
	out, err := demo(t, "act\nfilter type comment\nopen 1\nread 01\nact back\nfilter reset\nfilter sort asc\n1\nq")
	if err != nil {
		t.Fatal(err, out)
	}
	for _, v := range []string{"Example", "Conversation", "1/2 events", "sort asc", "Add example"} {
		if !strings.Contains(out, v) {
			t.Fatalf("missing %s: %s", v, out)
		}
	}
}
func TestActivityPages(t *testing.T) {
	const event = `{"id":"%d","type":"%s","actor":{"login":"ME"},"repo":{"name":"team/app"},"org":{"login":"Team"},"created_at":"2026-12-%02dT12:00:00Z","payload":{"number":7,"action":"opened"}}`
	calls := 0
	a, _ := testClient(t, func(r *http.Request) string {
		calls++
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
	if len(a.rows) != 20 || calls != 3 {
		t.Fatal("unexpected reload", calls)
	}
	run("refresh")
	if calls != 6 {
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
