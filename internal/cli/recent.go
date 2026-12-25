package cli

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
)

const activityPage = 20

var filterKeys = []string{"repo", "org", "type", "time", "sort"}

type timeline struct {
	events  []hub.Event
	filters map[string]string
	page    int
}

func (t timeline) choices(key string) []string {
	switch key {
	case "sort":
		return []string{"desc", "asc"}
	case "time":
		return []string{"today", "7d", "14d", "30d", "all"}
	}
	values := map[string]bool{}
	for _, e := range t.events {
		switch key {
		case "org":
			values[e.Org] = true
		case "repo":
			values[e.Repo] = true
		case "type":
			values[e.Type] = true
		}
	}
	delete(values, "")
	return append(slices.Sorted(maps.Keys(values)), "all")
}

func (t timeline) hints(words []string) []console.Hint {
	values := filterKeys
	if len(words)%2 == 0 {
		values = t.choices(words[len(words)-1])
	} else if len(words) == 1 {
		action := "back"
		if words[0] == "filter" {
			action = "reset"
		}
		values = append(slices.Clone(values), action)
	}
	var out []console.Hint
	for _, s := range values {
		if clean(s) == s {
			out = append(out, console.Hint{Text: s})
		}
	}
	return out
}

func dateWindow(value string, now time.Time) (string, string, error) {
	switch value {
	case "", "all":
		return "", "", nil
	case "today", "7d", "14d", "30d":
		days := map[string]int{"today": 1, "7d": 7, "14d": 14, "30d": 30}[value]
		return now.AddDate(0, 0, 1-days).Format(time.DateOnly), now.Format(time.DateOnly), nil
	}
	start, end, pair := strings.Cut(value, "..")
	if !pair {
		end = start
	}
	_, a := time.Parse(time.DateOnly, start)
	_, b := time.Parse(time.DateOnly, end)
	if a != nil || b != nil || start > end {
		return "", "", errors.New("use today, 7d, 14d, 30d or YYYY-MM-DD..YYYY-MM-DD in date order")
	}
	return start, end, nil
}

func matchesAny(value, options string) bool {
	if options == "" {
		return true
	}
	for v := range strings.SplitSeq(options, ",") {
		if strings.EqualFold(v, value) {
			return true
		}
	}
	return false
}
func (t timeline) selectEvents(now time.Time) ([]hub.Event, error) {
	f := t.filters
	first, last, err := dateWindow(f["time"], now)
	if err != nil {
		return nil, err
	}
	out := []hub.Event{}
	for _, e := range t.events {
		date := e.At.Format(time.DateOnly)
		if first != "" && (date < first || date > last) {
			continue
		}
		if !matchesAny(e.Org, f["org"]) || !matchesAny(e.Repo, f["repo"]) || !matchesAny(e.Type, f["type"]) {
			continue
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(x, y hub.Event) int {
		if f["sort"] == "asc" {
			return x.At.Compare(y.At)
		}
		return y.At.Compare(x.At)
	})
	return out, nil
}

func (a *App) recent(cmd string, args []string) error {
	t := a.timeline
	reload := false
	switch cmd {
	case "next":
		t.page++
	case "prev":
		t.page--
	case "refresh":
		reload = true
		a.client.Clear()
	case "act", "activity":
		if len(args) == 1 && args[0] == "back" {
			if t.filters == nil {
				return errors.New("start with act")
			}
			args = nil
		} else {
			t = timeline{filters: map[string]string{}, page: 1}
			reload = true
		}
	case "filter":
		if t.filters == nil {
			return errors.New("start with act to load your activity")
		}
		if len(args) == 0 {
			for _, key := range filterKeys {
				a.print("  %s  %s\n", a.Strong(console.Sky, key), clean(strings.Join(t.choices(key), " · ")))
			}
			a.printHint("filter type pr,review time 7d · filter reset")
			return nil
		}
		if len(args) == 1 && slices.Contains(filterKeys, args[0]) {
			a.print("  %s\n", clean(strings.Join(t.choices(args[0]), " · ")))
			return nil
		}
		t.filters = maps.Clone(t.filters)
		t.page = 1
		if len(args) == 1 && args[0] == "reset" {
			clear(t.filters)
			args = nil
		}
	}
	if len(args)%2 != 0 {
		return errors.New("use filter KEY VALUE · help act")
	}
	for i := 0; i < len(args); i += 2 {
		key, val := args[i], args[i+1]
		if !slices.Contains(filterKeys, key) || val == "" {
			return errors.New("choose repo, org, type, time or sort")
		}
		if val == "all" {
			delete(t.filters, key)
			continue
		}
		if key == "sort" && val != "asc" && val != "desc" {
			return errors.New("sort asc or sort desc")
		}
		if key == "repo" {
			for v := range strings.SplitSeq(val, ",") {
				if !validRepo(v) {
					return errors.New("use repo OWNER/REPO")
				}
			}
		}
		t.filters[key] = val
	}
	if reload {
		if _, _, err := dateWindow(t.filters["time"], time.Now()); err != nil {
			return err
		}
		events, err := a.client.Recent(a.ctx)
		if err != nil {
			return err
		}
		t.events = events
	}
	matches, err := t.selectEvents(time.Now())
	if err != nil {
		return err
	}
	pages := max(1, (len(matches)+activityPage-1)/activityPage)
	t.page = max(1, min(t.page, pages))
	a.timeline = t
	a.startPage("act")
	start := (t.page - 1) * activityPage
	batch := matches[start:min(start+activityPage, len(matches))]
	if a.jsonOut {
		return a.json(matches)
	}
	a.rows = nil
	var filters []string
	for _, k := range filterKeys[:4] {
		if v := t.filters[k]; v != "" {
			filters = append(filters, k+" "+clean(v))
		}
	}
	filters = append(filters, "sort "+cmp.Or(t.filters["sort"], "desc"))
	a.print("\n  %s  %d/%d events · page %d/%d · local time\n", a.Strong(console.Mint, "◆  My activity"), len(matches), len(t.events), t.page, pages)
	a.print("  %s  %s\n", a.Strong(console.Amber, "filter"), strings.Join(filters, " · "))
	a.printHint("GitHub · up to 300 events in 30 days · may be delayed")
	if len(t.events) > 0 {
		first, last := t.events[0].At, t.events[0].At
		for _, e := range t.events[1:] {
			if e.At.Before(first) {
				first = e.At
			}
			if e.At.After(last) {
				last = e.At
			}
		}
		a.printHint("Loaded " + first.Format(time.DateTime) + " → " + last.Format(time.DateTime))
	}
	day := ""
	for i := range batch {
		e := &batch[i]
		if d := e.At.Format("Mon 2006-01-02"); day != d {
			day = d
			a.print("\n  %s\n", a.Strong(console.Iris, day))
		}
		name := clean(e.Repo)
		if e.Number > 0 {
			name += fmt.Sprintf("#%d", e.Number)
		}
		detail := clean(strings.Join([]string{e.Action, e.Ref, cmp.Or(e.Title, e.Body)}, " "))
		a.rows = append(a.rows, row{Kind: "event", Name: name, Repo: e.Repo, ID: e.ID, Number: e.Number, recent: e})
		color := map[string]string{"push": console.Mint, "pr": console.Iris, "review": console.Amber, "issue": console.Coral, "comment": console.Sky}[e.Type]
		a.print("  %02d  %s  %s %s\n", i+1, a.Paint(console.Steel, e.At.Format("15:04")), a.Strong(cmp.Or(color, console.Soft), fmt.Sprintf("%-8s", clean(e.Type))), a.Strong(console.Sky, name))
		if detail != "" {
			a.print("        %s\n", short(detail, max(20, a.width-10)))
		}
	}
	if len(batch) == 0 {
		a.printHint("No matching activity in this feed · filter reset")
	}
	if len(batch) > 0 {
		a.printHint("open 01 · filter [Tab] · next / prev · refresh · act back")
	}
	return nil
}

func (a *App) openEvent(r row, selection string, thread bool) error {
	e := r.recent
	if validRepo(r.Repo) {
		if err := a.checkRepo(r.Repo); err != nil {
			return err
		}
		kind := "issue"
		if e.PR {
			kind = "pr"
		}
		if e.Number == 0 {
			kind = "commit"
		} else if thread || e.Body == "" || e.Type != "comment" && e.Type != "review" {
			r.Kind = kind
			return a.thread(r)
		}
		a.focus(repoTab{repo: r.Repo, kind: kind, number: e.Number})
	}
	a.print("\n  %s  %s · %s · %s\n", a.Strong(console.Iris, clean(e.Type)), e.At.Format("2006-01-02 15:04:05 MST"), clean(r.Name), clean(e.Action+" "+e.Ref))
	if e.Title != "" {
		a.print("  %s\n", clean(e.Title))
	}
	if e.Body != "" {
		a.markdown(e.Body)
	}
	if e.URL != "" {
		a.print("  %s\n", a.markLinks(console.Safe(e.URL), ""))
	}
	if !validRepo(r.Repo) {
		return nil
	}
	if e.Number > 0 {
		a.repoNav()
		a.linkHint()
		a.printHint(fmt.Sprintf("read %s · full conversation for %s · act back", selection, r.Name))
		return nil
	}
	if e.SHA != "" {
		a.printHint("Commit " + e.SHA)
		r.ID = e.SHA
		return a.commitInfo(r)
	}
	a.printHint("repo open " + r.Repo)
	return nil
}
