package cli

import (
	"errors"
	"fmt"
	"github.com/Bowen-Xue-ac2/x_git/internal/console"
	"strconv"
	"strings"
)

type pullInfo struct {
	Node          string `json:"node_id"`
	Draft, Merged bool
	State         string
	Head, Base    struct{ SHA, Ref string }
	Reviewers     []struct{ Login string } `json:"requested_reviewers"`
	Teams         []struct{ Slug string }  `json:"requested_teams"`
}

func (a *App) prAction(args []string) error {
	apply := args[len(args)-1] == "--apply"
	if apply {
		args = args[:len(args)-1]
	}
	c, p := args[0], arg(args, 1)
	sub := c == "review" && p == "request" || c == "ci" && p == "rerun"
	if sub {
		p = arg(args, 2)
	}
	r, err := a.pick(p)
	if err != nil || !validRepo(r.Repo) || r.Number <= 0 || !(r.Kind == "pr" || c == "unlabel" && r.Kind == "issue") {
		return errors.New("select a PR by list number, or an issue for unlabel")
	}
	if sub && len(args) != 4 || !sub && c != "unlabel" && len(args) != 2 {
		return errors.New("see help for PR action arguments")
	}
	if c == "ci" && !sub {
		return a.checks(r)
	}
	if c == "review" && !sub {
		return a.thread(r)
	}
	label := tail(args, 2)
	if c == "unlabel" && strings.TrimSpace(label) == "" {
		return errors.New("unlabel N LABEL")
	}
	a.print("  %s · %s#%d · %s\n", a.mode(), r.Repo, r.Number, clean(strings.Join(args, " ")))
	if c == "ci" {
		a.print("  Reruns may consume CI minutes\n")
	}
	if !apply {
		a.print("  Preview only · append --apply to submit\n")
		return nil
	}
	a.client.Clear()
	switch c {
	case "unlabel":
		if label == "." || label == ".." {
			return errors.New("invalid label")
		}
		err = a.client.Do(a.ctx, "DELETE", object(r)+"/labels/"+esc(label), nil, nil)
	case "review":
		login := strings.TrimPrefix(args[3], "@")
		if login == "" {
			return errors.New("review request N @USER")
		}
		err = a.client.Do(a.ctx, "POST", pull(r)+"/requested_reviewers", map[string][]string{"reviewers": {login}}, nil)
	case "ci":
		id, parse := strconv.ParseInt(args[3], 10, 64)
		if parse != nil || id <= 0 {
			return errors.New("ci rerun N CHECK_ID")
		}
		err = a.checkRuns(r, id)
	case "draft", "ready":
		var pr pullInfo
		if err = a.client.Get(a.ctx, pull(r), &pr); err != nil {
			return err
		}
		if pr.Node == "" || pr.State != "open" || pr.Merged {
			return errors.New("select an open PR")
		}
		if pr.Draft == (c == "draft") {
			a.print("  Already %s\n", c)
			return nil
		}
		action := "convertPullRequestToDraft"
		if c == "ready" {
			action = "markPullRequestReadyForReview"
		}
		q := "mutation($id:ID!){change:" + action + "(input:{pullRequestId:$id}){pullRequest{id isDraft}}}"
		var res struct {
			Errors []struct{ Message string }
			Data   struct {
				Change struct {
					PullRequest struct {
						ID      string
						IsDraft bool
					}
				}
			}
		}
		err = a.client.Mutate(a.ctx, q, map[string]string{"id": pr.Node}, &res)
		if err == nil {
			if len(res.Errors) > 0 {
				return errors.New(clean(res.Errors[0].Message))
			}
			updated := res.Data.Change.PullRequest
			if updated.ID != pr.Node || updated.IsDraft != (c == "draft") {
				return errors.New("change unconfirmed · reopen PR")
			}
		}
	}
	if err == nil {
		a.print("  Submitted · reopen or refresh to verify\n")
	}
	return err
}

func (a *App) checks(r row) error { return a.checkRuns(r, 0) }
func (a *App) checkRuns(r row, rerun int64) error {
	a.client.Clear()
	var pr pullInfo
	if err := a.client.Get(a.ctx, pull(r), &pr); err != nil {
		return err
	}
	if pr.Head.SHA == "" {
		return errors.New("missing PR head")
	}
	base := "/repos/" + r.Repo
	a.print("  Checks · %s#%d · %s\n", r.Repo, r.Number, clean(pr.Head.SHA))
	for pageNo := 1; pageNo <= 20; pageNo++ {
		var v struct {
			Checks []struct {
				ID                       int64
				Name, Status, Conclusion string
				Output                   struct{ Title string }
			} `json:"check_runs"`
		}
		endpoint := fmt.Sprintf("%s/commits/%s/check-runs?per_page=100&page=%d", base, esc(pr.Head.SHA), pageNo)
		if err := a.client.Get(a.ctx, endpoint, &v); err != nil {
			return err
		}
		for _, x := range v.Checks {
			if rerun != 0 {
				if x.ID != rerun {
					continue
				}
				if x.Status != "completed" {
					return errors.New("check is still running")
				}
				return a.client.Do(a.ctx, "POST", fmt.Sprintf("%s/check-runs/%d/rerequest", base, rerun), nil, nil)
			}
			state, color := x.Status, console.Amber
			if x.Conclusion != "" {
				state = x.Conclusion
			}
			switch state {
			case "success":
				color = console.Mint
			case "failure", "timed_out", "cancelled":
				color = console.Coral
			}
			a.print("  %d  %s  %s  %s\n", x.ID, a.Strong(color, clean(state)), clean(x.Name), clean(x.Output.Title))
		}
		if len(v.Checks) < 100 {
			if rerun != 0 {
				return errors.New("check ID missing from current PR head · run ci N")
			}
			if pageNo == 1 && len(v.Checks) == 0 {
				a.print("  No check runs\n")
			}
			return nil
		}
	}
	return errors.New("check run limit reached")
}
