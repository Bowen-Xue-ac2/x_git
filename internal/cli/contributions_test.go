package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
)

func sampleDates() hub.Calendar {
	var c hub.Calendar
	c.Weeks = append(c.Weeks, struct{ ContributionDays []hub.Day }{[]hub.Day{
		{Date: "2024-01-31", ContributionCount: 2},
		{Date: "2024-02-01", ContributionCount: 0},
		{Date: "2024-02-15", ContributionCount: 16},
		{Date: "2024-02-29", ContributionCount: 123},
		{Date: "2024-03-01", ContributionCount: 4},
	}})
	return c
}
func TestCalendarBoundaries(t *testing.T) {
	c := sampleDates()
	m, err := period(c, "month", "", -1)
	if err != nil || m.start.Format(ym) != "2024-02" || m.count != 139 || m.active != 2 || m.end.Day() != 29 || !m.partial {
		t.Fatal(err, m)
	}
	a := &App{width: 80}
	rows := a.monthRows(m)
	if !strings.HasPrefix(rows[1], strings.Repeat(" ", 21)+"01:0") || !strings.Contains(rows[1], "02:–") || !strings.Contains(rows[3], "15:16") || !strings.Contains(rows[5], "29:123") {
		t.Fatal(rows)
	}
	w, err := period(c, "week", "2024-03-01", 0)
	if err != nil || w.count != 127 || w.active != 2 || w.start.Format(ymd) != "2024-02-24" {
		t.Fatal(err, w)
	}
	if days := a.dailyRows(w); len(days) != 7 || !strings.Contains(days[5], "2024-02-29 Thu  123") {
		t.Fatal(days)
	}
	for _, s := range []string{"2024-02-30", "2024-02", "2024-03-02", "2023-11-30"} {
		if _, e := period(c, "day", s, 0); e == nil {
			t.Fatal(s)
		}
	}
	if _, e := period(c, "month", "", 1); e == nil {
		t.Fatal("future month")
	}
}
func TestContributionSwitch(t *testing.T) {
	var b bytes.Buffer
	a := &App{Streams: console.Streams{Out: &b, Err: &b, TTY: true, Color: true}, ctx: t.Context(), client: hub.Demo(), demo: true, loop: true, width: 80}
	if e := a.home(""); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(b.String(), "DD:count") {
		t.Fatal(b.String())
	}
	for _, cmd := range []string{"week", "prev", "next", "month", "prev", "next", "year", "home", "week"} {
		b.Reset()
		if e := a.run([]string{cmd}); e != nil {
			t.Fatal(cmd, e)
		}
		for _, line := range strings.Split(b.String(), "\n") {
			if widthOf(line) >= 80 {
				t.Fatalf("%s line %d cols: %q", cmd, widthOf(line), line)
			}
		}
		if !strings.Contains(b.String(), "["+a.defaultView()+"]") {
			t.Fatal(cmd, b.String())
		}
	}
	if !strings.Contains(b.String(), time.Now().UTC().Format(ymd)) || len(a.rows) != 1 {
		t.Fatal(b.String())
	}
}
func TestViewPreference(t *testing.T) {
	a := App{Streams: console.Streams{TTY: true}, loop: true, cfgFile: filepath.Join(t.TempDir(), "accounts.json")}
	a.remember("week")
	b := App{cfgFile: a.cfgFile}
	b.loadView()
	if b.defaultView() != "week" {
		t.Fatal(b.view)
	}
	if _, e := os.Stat(a.cfgFile); !os.IsNotExist(e) {
		t.Fatal("account file changed")
	}
	a.demo = true
	a.remember("year")
	b.loadView()
	if b.defaultView() != "week" {
		t.Fatal("demo changed user preference")
	}
}
