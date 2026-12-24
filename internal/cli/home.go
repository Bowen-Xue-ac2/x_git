package cli

import (
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	"math"
	"strings"
	"time"
)

// A slow API response must not block keyboard input or replace a later command.
func (a *App) startup() error {
	if a.demo || a.client.Token == "" {
		return a.home("")
	}
	a.last = []string{"profile", ""}
	a.print("\n  %s  %s  %s\n", a.Strong(console.Mint, "◆  X_GIT"), a.Paint(console.Iris, version), a.mode())
	a.printHint("Profile loading · home for calendar and pins · act · repo · inbox · ? help")
	c, ctx := a.client, a.ctx
	if a.Panel != nil {
		path, owner := a.chartPath(), a.user
		if v, ok := loadChart(path, owner, time.Now()); ok {
			a.printHint("Cached contributions · " + v.Saved.Local().Format("15:04:05") + " · refreshing")
			a.charts(v.Counts)
		}
		a.Panel.Load = func() func() {
			p, err := c.Profile(ctx, "")
			if err == nil {
				saveChart(path, owner, p, time.Now())
			}
			return func() { _ = a.renderHome("", p, err) }
		}
	} else {
		go func() { _, _ = c.Profile(ctx, "") }()
	}
	return nil
}

func (a *App) home(user string) error {
	var p hub.Profile
	var err error
	if a.client.Token != "" || user != "" {
		p, err = a.client.Profile(a.ctx, strings.TrimPrefix(user, "@"))
	}
	return a.renderHome(user, p, err)
}

func (a *App) renderHome(user string, p hub.Profile, err error) error {
	a.rows = nil
	a.last = []string{"profile", user}
	a.print("\n  %s  %s     %s\n", a.Strong(console.Mint, "◆  X_GIT"), a.Paint(console.Iris, version), a.Paint(console.Steel, "GITHUB  /  "+a.mode()))
	if a.client.Token != "" || user != "" {
		if err != nil {
			a.print("  %s\n", a.Paint(console.Coral, err.Error()))
			if !a.loop && p.Login == "" {
				return err
			}
		}
		if p.Login != "" {
			a.print("  %s  %s  %s\n", a.Strong(console.Sky, "@"+clean(p.Login)), clean(p.Name), a.Paint(console.Soft, clean(p.Location)))
			if p.Bio != "" {
				a.print("  %s\n", short(clean(p.Bio), a.width-4))
			}
			a.print("  %s repos    %s followers    %s following\n", a.num(p.Repositories.TotalCount), a.num(p.Followers.TotalCount), a.num(p.Following.TotalCount))
			if p.Activity != nil && len(p.Activity.Calendar.Weeks) > 0 {
				a.charts(*p.Activity)
			} else {
				a.print("  Contributions unavailable · login for GraphQL access\n")
			}
			for _, x := range p.PinnedItems.Nodes {
				a.rows = append(a.rows, row{Kind: "repo", Name: x.NameWithOwner})
			}
		}
	} else {
		a.print("\n  Public mode · login for your contribution calendar, radar and inbox.\n  Try  repo open octocat/Hello-World  or  profile octocat\n")
	}
	remoteCount := len(a.rows)
	if remoteCount > 0 {
		a.print("\n  %s\n", a.Paint(console.Amber, "★  GITHUB PINNED"))
		a.listRows()
	}
	if user == "" || strings.EqualFold(strings.TrimPrefix(user, "@"), a.user) {
		for _, name := range a.cfg.Pins[a.user] {
			found := false
			for _, r := range a.rows {
				if strings.EqualFold(r.Name, name) {
					found = true
				}
			}
			if !found {
				a.rows = append(a.rows, row{Kind: "repo", Name: name})
			}
		}
	}
	if len(a.rows) > remoteCount {
		a.print("\n  %s\n", a.Paint(console.Iris, "☆  LOCAL FAVORITES"))
		a.listRowsFrom(remoteCount)
	}
	a.print("\n  %s   %s   %s   %s   %s", a.Paint(console.Sky, "repo"), a.Paint(console.Amber, "stars"), a.Paint(console.Mint, "search"), a.Paint(console.Coral, "inbox"), a.Paint(console.Iris, "cs"))
	a.print("   %s", a.Strong(console.Mint, "act"))
	if a.width < 83 {
		a.print("\n")
	} else {
		a.print("     ")
	}
	a.print("  %s\n", a.Paint(console.Steel, "Tab complete  ·  ? help  ·  q quit"))
	return nil
}
func (a *App) num(n int) string { return a.Strong(console.Amber, fmt.Sprint(n)) }

// Plot four independent axes with Unicode braille dots. Percentages stay linear.
func drawRadar(n [4]int, total int) []string {
	var dots [7][13]rune
	set := func(x, y int) {
		if x >= 0 && x < 26 && y >= 0 && y < 28 {
			dots[y/4][x/2] |= [2][4]rune{{1, 2, 4, 64}, {8, 16, 32, 128}}[x%2][y%4]
		}
	}
	type point struct{ x, y int }
	line := func(p, q point, step int) {
		m := max(1, int(math.Max(math.Abs(float64(p.x-q.x)), math.Abs(float64(p.y-q.y)))))
		for i := 0; i <= m; i += step {
			set(p.x+(q.x-p.x)*i/m, p.y+(q.y-p.y)*i/m)
		}
	}
	v := [4]point{{0, -12}, {12, 0}, {0, 12}, {-12, 0}}
	var poly [4]point
	for i, d := range v {
		z := v[(i+1)%4]
		line(point{12 + d.x, 13 + d.y}, point{12 + z.x, 13 + z.y}, 3)
		line(point{12, 13}, point{12 + d.x, 13 + d.y}, 3)
		radius := int(math.Round(12 * float64(n[i]) / float64(total)))
		if n[i] > 0 {
			radius = max(1, radius)
		}
		poly[i] = point{12 + d.x*radius/12, 13 + d.y*radius/12}
	}
	for i, p := range poly {
		line(p, poly[(i+1)%4], 1)
		set(p.x+1, p.y)
		set(p.x, p.y+1)
	}
	labels := make([]string, 7)
	for i, r := range dots {
		var b strings.Builder
		for _, x := range r {
			b.WriteRune(0x2800 + x)
		}
		labels[i] = "      " + b.String() + "    "
		if i == 3 {
			labels[i] = "Rev   " + b.String() + " PRs"
		}
	}
	return labels
}
