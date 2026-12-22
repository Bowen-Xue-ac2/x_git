package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
)

const ymd = "2006-01-02"
const ym = "2006-01"

func (a *App) defaultView() string {
	switch a.view {
	case "week", "year":
		return a.view
	}
	return "month"
}
func (a *App) viewFile() string { return filepath.Join(filepath.Dir(a.cfgFile), "contribution-view") }
func (a *App) loadView() {
	b, e := os.ReadFile(a.viewFile())
	if e == nil {
		a.view = strings.TrimSpace(string(b))
	}
}
func (a *App) remember(mode string) {
	if mode == a.view {
		return
	}
	a.view = mode
	// Store only the layout preference, separately from all account metadata.
	if !a.loop || !a.TTY || a.demo || a.cfgFile == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(a.cfgFile), 0700) != nil || os.WriteFile(a.viewFile(), []byte(mode+"\n"), 0600) != nil {
		fmt.Fprintln(a.Err, "View changed for this session only · could not save preference")
	}
}

type interval struct {
	mode                string
	start, end          time.Time
	days                map[string]hub.Day
	count, active, peak int
	partial             bool
}

func period(c hub.Calendar, mode, anchor string, move int) (interval, error) {
	v := interval{mode: mode, days: make(map[string]hub.Day)}
	var first, last time.Time
	for _, w := range c.Weeks {
		for _, d := range w.ContributionDays {
			t, e := time.Parse(ymd, d.Date)
			if e != nil {
				continue
			}
			if first.IsZero() || t.Before(first) {
				first = t
			}
			if t.After(last) {
				last = t
			}
			v.days[d.Date] = d
		}
	}
	if last.IsZero() {
		return v, errors.New("no GitHub contribution dates available")
	}
	t := last
	if anchor != "" {
		layout := ymd
		if mode == "month" {
			layout = ym
		}
		date, e := time.Parse(layout, anchor)
		if e != nil || mode == "year" {
			return v, errors.New("use month YYYY-MM, week YYYY-MM-DD, day YYYY-MM-DD or year")
		}
		t = date
	}
	switch mode {
	case "month":
		v.start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, move, 0)
		v.end = v.start.AddDate(0, 1, -1)
	case "week":
		v.end = t.AddDate(0, 0, 7*move)
		if move > 0 && v.end.After(last) && t.Before(last) {
			v.end = last
		}
		v.start = v.end.AddDate(0, 0, -6)
	case "day":
		v.start = t
		v.end = t
	case "year":
		if move != 0 {
			return v, errors.New("use month or week to page through contributions")
		}
		v.start = first
		v.end = last
	}
	if v.end.Before(first) || v.start.After(last) || mode == "week" && v.end.After(last) {
		return v, fmt.Errorf("available dates · %s to %s", first.Format(ymd), last.Format(ymd))
	}
	if v.end.After(last) {
		v.end = last
	}
	for t := v.start; !t.After(v.end); t = t.AddDate(0, 0, 1) {
		d, ok := v.days[t.Format(ymd)]
		if !ok {
			v.partial = true
			continue
		}
		n := d.ContributionCount
		v.count += n
		if n > 0 {
			v.active++
		}
		v.peak = max(v.peak, n)
	}
	return v, nil
}

func (a *App) contributions(mode, anchor string, move int) error {
	user := ""
	if arg(a.last, 0) == "profile" || arg(a.last, 0) == "chart" {
		user = arg(a.last, 1)
	}
	p, e := a.client.Profile(a.ctx, strings.TrimPrefix(user, "@"))
	if e != nil {
		return e
	}
	if p.Activity == nil {
		return errors.New("login for contribution data")
	}
	v, e := period(p.Activity.Calendar, mode, anchor, move)
	if e != nil {
		return e
	}
	if mode == "day" {
		d, ok := v.days[v.end.Format(ymd)]
		if !ok {
			return errors.New("no data for this date")
		}
		if a.jsonOut {
			return a.json(d)
		}
		a.print("  @%s   %s   %s contributions\n", clean(p.Login), v.end.Format("Mon 2006-01-02"), a.num(d.ContributionCount))
		return nil
	}
	if a.jsonOut {
		var days []hub.Day
		for t := v.start; !t.After(v.end); t = t.AddDate(0, 0, 1) {
			if d, ok := v.days[t.Format(ymd)]; ok {
				days = append(days, d)
			}
		}
		return a.json(days)
	}
	a.remember(mode)
	if move != 0 {
		if mode == "month" {
			anchor = v.start.Format(ym)
		} else {
			anchor = v.end.Format(ymd)
		}
	}
	a.last = []string{"chart", user, anchor}
	a.print("  %s   %s\n", a.Strong(console.Sky, "@"+clean(p.Login)), a.Paint(console.Soft, "Contributions"))
	a.renderActivity(*p.Activity, v)
	return nil
}

func (a *App) charts(x hub.Activity) {
	v, e := period(x.Calendar, a.defaultView(), "", 0)
	if e != nil {
		a.print("  No classified activity · dates unavailable\n")
		return
	}
	a.renderActivity(x, v)
}
func level(d hub.Day) int {
	if d.ContributionCount == 0 {
		return 0
	}
	switch d.ContributionLevel {
	case "FOURTH_QUARTILE":
		return 4
	case "THIRD_QUARTILE":
		return 3
	case "SECOND_QUARTILE":
		return 2
	}
	return 1
}
func (a *App) amount(d hub.Day) string {
	s := strconv.Itoa(d.ContributionCount)
	if d.ContributionCount == 0 {
		return a.Paint(console.Steel, s)
	}
	return a.Strong([]string{"", console.Sky, console.Mint, console.Amber, console.Coral}[level(d)], s)
}

func (a *App) monthRows(v interval) []string {
	cell := max(7, 4+len(strconv.Itoa(v.peak)))
	if a.width < 52 && v.peak < 100 {
		cell = 6
	}
	cols := min(7, (a.width-3)/cell)
	if cols < 7 {
		// A wrapped weekday grid is ambiguous. Use one explicit date per row.
		return a.dailyRows(v)
	}
	var rows []string
	header := ""
	for _, s := range []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"} {
		header += fmt.Sprintf("%-*s", cell, s)
	}
	rows = append(rows, a.Paint(console.Soft, header))
	row := strings.Repeat(" ", cell*((int(v.start.Weekday())+6)%7))
	for t := v.start; !t.After(v.end); t = t.AddDate(0, 0, 1) {
		d, ok := v.days[t.Format(ymd)]
		date := t.Format("02")
		if !ok {
			row += fmt.Sprintf("%-*s", cell, date+":–")
		} else {
			n := len(strconv.Itoa(d.ContributionCount))
			row += a.Paint(console.Soft, date) + a.Paint(console.Steel, ":") + a.amount(d) + strings.Repeat(" ", cell-3-n)
		}
		if t.Weekday() == time.Sunday || t.Equal(v.end) {
			rows = append(rows, row)
			row = ""
		}
	}
	return rows
}
func (a *App) dailyRows(v interval) []string {
	maxBar := max(3, min(27, a.width-25))
	digits := max(3, len(strconv.Itoa(v.peak)))
	var rows []string
	for t := v.start; !t.After(v.end); t = t.AddDate(0, 0, 1) {
		d, ok := v.days[t.Format(ymd)]
		row := a.Paint(console.Sky, t.Format(ymd)) + " " + a.Paint(console.Soft, t.Format("Mon")) + "  "
		if ok {
			n := d.ContributionCount
			row += strings.Repeat(" ", digits-len(strconv.Itoa(n))) + a.amount(d)
			if n > 0 {
				row += "  " + a.Paint(console.Mint, strings.Repeat("█", max(1, (n*maxBar+v.peak/2)/v.peak)))
			}
		} else {
			row += "  –"
		}
		rows = append(rows, row)
	}
	return rows
}
func (a *App) yearRows(c hub.Calendar) []string {
	var rows []string
	limit := max(12, a.width-8)
	for offset := 0; offset < len(c.Weeks); offset += limit {
		weeks := c.Weeks[offset:min(len(c.Weeks), offset+limit)]
		months := []rune(strings.Repeat(" ", len(weeks)))
		var lines [7]string
		next := 0
		for i, w := range weeks {
			cells := [7]string{}
			for _, d := range w.ContributionDays {
				t, e := time.Parse(ymd, d.Date)
				if e != nil {
					continue
				}
				if t.Day() <= 7 && i >= next && i+3 <= len(months) {
					copy(months[i:], []rune(t.Format("Jan")))
					next = i + 4
				}
				lv := level(d)
				cells[t.Weekday()] = a.Paint([]string{"238", "22", "29", "35", "84"}[lv], string([]rune("·░▒▓█")[lv]))
			}
			for j, s := range cells {
				if s == "" {
					s = " "
				}
				lines[j] += s
			}
		}
		rows = append(rows, "    "+a.Paint(console.Soft, string(months)))
		for i, line := range lines {
			rows = append(rows, time.Weekday(i).String()[:3]+" "+line)
		}
	}
	return rows
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func widthOf(s string) int { return utf8.RuneCountInString(sgr.ReplaceAllString(s, "")) }
func (a *App) renderActivity(x hub.Activity, v interval) {
	title := v.start.Format("Jan 2006")
	var rows []string
	switch v.mode {
	case "week":
		title = v.start.Format("Jan 02") + " – " + v.end.Format("Jan 02")
		rows = a.dailyRows(v)
	case "month":
		rows = a.monthRows(v)
	case "year":
		title = "Last year"
		rows = a.yearRows(x.Calendar)
	}
	summary := fmt.Sprintf("%s total  ·  %d active days", a.num(v.count), v.active)
	if v.mode == "year" {
		summary = fmt.Sprintf("%s contributions  ·  %d active days", a.num(x.Calendar.TotalContributions), v.active)
	}
	heading := a.Strong(console.Sky, title) + "  ·  " + summary
	if widthOf(heading) > a.width-3 {
		heading = a.Strong(console.Sky, title) + "\n  " + summary
	}
	counts := [4]int{x.Commits, x.PRs, x.Issues, x.Reviews}
	total := x.Commits + x.PRs + x.Issues + x.Reviews
	var right []string
	if total > 0 {
		right = append(right, a.Strong(console.Iris, "   ACTIVITY RADAR · 1y"), "         Commits")
		for _, s := range drawRadar(counts, total) {
			right = append(right, a.Paint(console.Mint, s))
		}
		right = append(right, "          Issues")
	}
	left := append([]string{heading}, rows...)
	if v.mode != "year" {
		hint := "prev / next   ·   day YYYY-MM-DD"
		if a.width < 36 {
			hint = "prev / next   day DATE"
		}
		if v.mode == "month" && len(rows) <= 7 {
			if a.width >= 51 {
				hint = "DD:count    " + hint
			} else {
				left = append(left, "DD:count")
			}
		}
		if v.partial {
			left = append(left, "– missing · partial total")
		}
		left = append(left, a.Paint(console.Soft, hint))
	}
	size := 0
	for _, s := range left {
		size = max(size, widthOf(s))
	}
	a.print("\n")
	if len(right) > 0 && a.width >= size+28 {
		for i := 0; i < max(len(left), len(right)); i++ {
			l, r := arg(left, i), arg(right, i)
			a.print("  %s%s%s\n", l, strings.Repeat(" ", size+2-widthOf(l)), r)
		}
	} else {
		for _, s := range left {
			a.print("  %s\n", s)
		}
		if a.width >= 50 {
			for _, s := range right {
				a.print("  %s\n", s)
			}
		}
	}
	if total == 0 {
		a.print("  No classified activity\n")
	} else {
		labels := []string{"Commits", "PRs", "Issues", "Reviews"}
		colors := []string{console.Mint, console.Sky, console.Iris, console.Amber}
		line := "  " + a.Paint(console.Soft, "1y")
		for j, n := range counts {
			part := fmt.Sprintf("  %s %d %.1f%%", a.Paint(colors[j], labels[j]), n, 100*float64(n)/float64(total))
			if widthOf(line)+widthOf(part) >= a.width {
				a.print("%s\n", line)
				line = ""
			}
			line += part
		}
		a.print("%s\n", line)
	}
	if x.Restricted > 0 {
		a.print("  %d restricted · calendar totals may differ\n", x.Restricted)
	}
	var tabs []string
	for _, tab := range []string{"month", "week", "year"} {
		if tab == v.mode {
			tabs = append(tabs, a.Strong(console.Amber, "["+tab+"]"))
		} else {
			tabs = append(tabs, a.Paint(console.Sky, tab))
		}
	}
	a.print("  %s\n", strings.Join(tabs, "   "))
}
