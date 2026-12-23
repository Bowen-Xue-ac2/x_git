package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

// Keep the initial order and stable database IDs. Never replace the profile
// from a list of local favorites, or apply old row numbers to a changed list.
type profilePin struct {
	Name string `json:"nameWithOwner"`
	ID   int64  `json:"databaseId"`
}
type pinPlan struct {
	Login         string
	Before, After []profilePin
}

func pinIndex(items []profilePin, name string) int {
	return slices.IndexFunc(items, func(x profilePin) bool { return strings.EqualFold(x.Name, name) })
}
func (p pinPlan) change(x profilePin, add bool) (pinPlan, error) {
	if !validRepo(x.Name) || x.ID <= 0 {
		return p, errors.New("invalid repository identity")
	}
	i := pinIndex(p.After, x.Name)
	if add && i >= 0 {
		return p, fmt.Errorf("%s is already selected", x.Name)
	}
	if !add && i < 0 {
		return p, fmt.Errorf("%s is not selected on GitHub", x.Name)
	}
	if add && len(p.After) >= 6 {
		return p, errors.New("all six pins used · unpin a repository first")
	}
	p.After = slices.Clone(p.After)
	if !add {
		p.After = slices.Delete(p.After, i, i+1)
		return p, nil
	}
	// Undoing a removal should restore the original position.
	if old := pinIndex(p.Before, x.Name); old >= 0 {
		for j, it := range p.After {
			pos := pinIndex(p.Before, it.Name)
			if pos < 0 || pos > old {
				p.After = slices.Insert(p.After, j, x)
				return p, nil
			}
		}
	}
	p.After = append(p.After, x)
	return p, nil
}

func (a *App) readPins() (pinPlan, error) {
	if a.client.Token == "" {
		return pinPlan{}, errors.New("login to sync GitHub profile pins")
	}
	if a.demo {
		return pinPlan{Login: "demo", Before: []profilePin{{"demo/terminal", 1}}, After: []profilePin{{"demo/terminal", 1}}}, nil
	}
	const query = `query { viewer { login viewerCanChangePinnedItems pinnedItemsRemaining
 pinnedItems(first:6) { totalCount nodes { __typename ... on Repository { nameWithOwner databaseId } } }
 } }`
	var reply struct {
		Data struct {
			Viewer struct {
				Login                      string
				ViewerCanChangePinnedItems bool
				PinnedItemsRemaining       int
				PinnedItems                struct {
					TotalCount int
					Nodes      []profilePin
				}
			}
		}
		Errors []struct{ Message string }
	}
	a.client.Clear()
	if err := a.client.Do(a.ctx, "POST", "/graphql", map[string]string{"query": query}, &reply); err != nil {
		return pinPlan{}, err
	}
	v := reply.Data.Viewer
	pins := v.PinnedItems.Nodes
	if len(reply.Errors) > 0 || v.Login == "" || !v.ViewerCanChangePinnedItems || len(pins) != v.PinnedItems.TotalCount || len(pins)+v.PinnedItemsRemaining != 6 {
		return pinPlan{}, errors.New("cannot confirm the complete GitHub profile pin list")
	}
	for _, x := range pins {
		if !validRepo(x.Name) || x.ID <= 0 {
			return pinPlan{}, errors.New("profile includes a gist or unknown item · use Customize your pins on GitHub")
		}
	}
	return pinPlan{Login: v.Login, Before: pins, After: slices.Clone(pins)}, nil
}

func (a *App) showPinPlan(p pinPlan) {
	title := "GitHub profile"
	if !slices.Equal(p.Before, p.After) {
		title = "GitHub profile preview"
	}
	a.print("\n  %s  @%s  ·  %d/6 selected\n", a.Strong(console.Mint, title), clean(p.Login), len(p.After))
	for _, it := range p.Before {
		if pinIndex(p.After, it.Name) < 0 {
			a.print("  %s  %s\n", a.Paint(console.Coral, "−"), clean(it.Name))
		}
	}
	for i, it := range p.After {
		marker := " "
		if pinIndex(p.Before, it.Name) < 0 {
			marker = a.Paint(console.Mint, "+")
		}
		a.print("  %s  %02d  %s\n", marker, i+1, clean(it.Name))
	}
}
