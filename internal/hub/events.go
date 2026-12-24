package hub

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Event holds only the fields used for the account timeline and detail view.
type Event struct {
	ID, Type, Repo, Org, Action, Title, Ref, SHA, URL string
	At                                                time.Time
	Number                                            int
	PR                                                bool
	Body                                              string `json:"-"`
}

type eventObject struct {
	Number                   int
	Commit                   string `json:"commit_id"`
	Tag                      string `json:"tag_name"`
	Title, Body, State, Path string
	HTML                     string    `json:"html_url"`
	Pull                     *struct{} `json:"pull_request"`
}

type apiEvent struct {
	ID, Type   string
	Created    time.Time `json:"created_at"`
	Repo       struct{ Name string }
	Org, Actor struct{ Login string }
	Payload    struct {
		Action, Ref, Head               string
		RefType                         string `json:"ref_type"`
		Number                          int
		Issue, Comment, Review, Release eventObject
		Pull                            eventObject `json:"pull_request"`
	}
}

func (v apiEvent) event() Event {
	p := v.Payload
	e := Event{ID: v.ID, Type: strings.ToLower(strings.TrimSuffix(v.Type, "Event")), At: v.Created.Local(), Repo: v.Repo.Name, Org: v.Org.Login, Action: p.Action, Ref: strings.TrimPrefix(p.Ref, "refs/heads/")}
	e.Number, e.Title, e.URL = p.Issue.Number, p.Issue.Title, p.Issue.HTML
	e.PR = p.Issue.Pull != nil || strings.HasPrefix(v.Type, "PullRequest")
	if p.Pull.Number != 0 || p.Number != 0 {
		e.Number, e.Title, e.URL = p.Pull.Number, p.Pull.Title, p.Pull.HTML
		if e.Number == 0 {
			e.Number = p.Number
		}
	}
	switch v.Type {
	case "PushEvent":
		e.SHA = p.Head
	case "PullRequestEvent":
		e.Type = "pr"
	case "IssuesEvent":
		e.Type = "issue"
	case "IssueCommentEvent", "PullRequestReviewCommentEvent", "CommitCommentEvent":
		e.Type = "comment"
		e.Body, e.URL = p.Comment.Body, p.Comment.HTML
		if p.Comment.Path != "" {
			e.Ref = p.Comment.Path
		}
		e.SHA = p.Comment.Commit
	case "PullRequestReviewEvent":
		e.Type = "review"
		e.Body, e.URL = p.Review.Body, p.Review.HTML
		if p.Review.State != "" {
			e.Action = p.Review.State
		}
	case "ReleaseEvent":
		e.Title, e.Body, e.URL = p.Release.Tag, p.Release.Body, p.Release.HTML
	case "WatchEvent":
		e.Type = "star"
	case "CreateEvent", "DeleteEvent":
		e.Action = p.RefType
	}
	return e
}

// Fetch the authenticated actor's events, not their received news feed.
// Filter after collecting all available pages, including older matches.
func (c *Client) Recent(ctx context.Context) ([]Event, error) {
	if c.Token == "" {
		return nil, errors.New("login required for personal activity")
	}
	var viewer struct{ Login string }
	// Only reuse an authenticated GraphQL viewer on this client. Looking up
	// another user's profile never changes the activity owner.
	c.mu.Lock()
	viewer.Login = c.viewer
	c.mu.Unlock()
	if viewer.Login == "" {
		if err := c.Get(ctx, "/user", &viewer); err != nil {
			return nil, err
		}
	}
	if viewer.Login == "" {
		return nil, errors.New("missing GitHub login")
	}
	seen := map[string]bool{}
	events := []Event{}
	var pages [3][]apiEvent
	var errs [3]error
	var wg sync.WaitGroup
	for i := range pages {
		wg.Go(func() {
			path := fmt.Sprintf("/users/%s/events?per_page=100&page=%d", url.PathEscape(viewer.Login), i+1)
			errs[i] = c.Get(ctx, path, &pages[i])
		})
	}
	wg.Wait()
	for i, batch := range pages {
		if errs[i] != nil {
			return nil, errs[i]
		}
		for _, v := range batch {
			if seen[v.ID] || v.Created.IsZero() || !strings.EqualFold(v.Actor.Login, viewer.Login) {
				continue
			}
			seen[v.ID] = true
			events = append(events, v.event())
		}
		if len(batch) < 100 {
			break
		}
	}
	return events, nil
}
