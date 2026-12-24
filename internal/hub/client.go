package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type cached struct {
	at   time.Time
	data []byte
}
type Client struct {
	Token      string
	HTTP       *http.Client
	mu         sync.Mutex
	cache      map[string]cached
	generation uint64
	viewer     string
	Demo       bool
}

func New(token string) *Client {
	return &Client{Token: token, HTTP: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *Client) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = nil
	c.viewer = ""
	c.generation++
}
func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.Do(ctx, "GET", path, nil, out)
}
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, ".."+"/") {
		return errors.New("invalid endpoint")
	}
	var b []byte
	var err error
	if body != nil {
		b, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	return c.request(ctx, method, path, b, out, method == "GET" || path == "/graphql")
}

// GraphQL writes must obey the same offline, authorization and cache rules as REST writes.
func (c *Client) Mutate(ctx context.Context, query string, vars map[string]string, out any) error {
	b, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	return c.request(ctx, "POST", "/graphql", b, out, false)
}
func (c *Client) request(ctx context.Context, method, path string, b []byte, out any, read bool) error {
	if !read && c.Token == "" {
		return errors.New("login required")
	}
	if c.Demo && !read {
		return errors.New("offline demo · write disabled")
	}
	key := path + string(b)
	// A stale Codespace state could lead to stopping another session.
	cacheable := read && !strings.HasPrefix(path, "/user/codespaces")
	if !read {
		c.Clear()
	}
	c.mu.Lock()
	data := c.cache[key]
	generation := c.generation
	c.mu.Unlock()
	if !cacheable || time.Since(data.at) > time.Minute {
		req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, bytes.NewReader(b))
		if err != nil {
			return errors.New("invalid request")
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		req.Header.Set("User-Agent", "x_git-alpha-1")
		req.Header.Set("Accept", "application/vnd.github+json")
		if len(b) != 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.HTTP.Do(req)
		if err != nil {
			if !read {
				return errors.New("delivery uncertain · check remote state before retrying")
			}
			return errors.New("GitHub unavailable · check network or proxy, then refresh")
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			msg := http.StatusText(res.StatusCode)
			switch res.StatusCode {
			case 401:
				msg = "sign in with login"
			case 404:
				msg = "not found or not visible to this account"
			case 403, 429:
				msg = "check permissions, organization policy or rate limits"
			case 409, 422:
				msg = "conflict or invalid request · inspect remote changes and branch rules"
			}
			return fmt.Errorf("GitHub %d · %s", res.StatusCode, msg)
		}
		if out == nil {
			return nil
		}
		const max = 16 << 20
		buf, err := io.ReadAll(io.LimitReader(res.Body, max+1))
		if err != nil || len(buf) > max {
			return errors.New("response incomplete or larger than 16 MiB")
		}
		data = cached{time.Now(), buf}
		if cacheable && (len(buf) < 1<<20 || strings.HasPrefix(path, "/users/") && strings.Contains(path, "/events?")) {
			c.mu.Lock()
			if generation == c.generation {
				if c.cache == nil || len(c.cache) >= 80 {
					c.cache = make(map[string]cached)
				}
				c.cache[key] = data
			}
			c.mu.Unlock()
		}
	}
	if raw, ok := out.(*[]byte); ok {
		*raw = bytes.Clone(data.data)
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data.data))
	dec.UseNumber()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("unexpected GitHub response")
	}
	return nil
}

type Day struct {
	Date, ContributionLevel    string
	Weekday, ContributionCount int
}
type Calendar struct {
	TotalContributions int
	Weeks              []struct{ ContributionDays []Day }
}
type Activity struct {
	Calendar                                  Calendar
	Commits, Issues, PRs, Reviews, Restricted int
}
type Count struct{ TotalCount int }
type Profile struct {
	Login, Name, Bio, Location, Company, URL string
	Followers, Following, Repositories       Count
	PinnedItems                              struct {
		Nodes []struct{ NameWithOwner string }
	}
	Activity *Activity
}

const profileFields = `login name bio location company url
 followers {totalCount} following {totalCount} repositories(ownerAffiliations:[OWNER]){totalCount}
 pinnedItems(first:6,types:[REPOSITORY]){nodes{... on Repository{nameWithOwner}}}
 activity:contributionsCollection {
 commits:totalCommitContributions issues:totalIssueContributions
 prs:totalPullRequestContributions reviews:totalPullRequestReviewContributions
 restricted:restrictedContributionsCount
 calendar:contributionCalendar{totalContributions weeks{contributionDays{date weekday contributionCount contributionLevel}}}
 }`

func (c *Client) Profile(ctx context.Context, user string) (Profile, error) {
	var p Profile
	if c.Token == "" {
		if user == "" {
			return p, errors.New("login to view your profile or use profile USER")
		}
		var u struct {
			Login, Name, Bio, Location, Company string
			Followers, Following                int
			Repos                               int `json:"public_repos"`
		}
		if err := c.Get(ctx, "/users/"+url.PathEscape(user), &u); err != nil {
			return p, err
		}
		p.Login = u.Login
		p.Name = u.Name
		p.Bio = u.Bio
		p.Location = u.Location
		p.Company = u.Company
		p.Followers.TotalCount = u.Followers
		p.Following.TotalCount = u.Following
		p.Repositories.TotalCount = u.Repos
		return p, nil
	}
	q := "query { person:viewer {" + profileFields + "} }"
	vars := map[string]string{}
	if user != "" {
		q = "query($login:String!){ person:user(login:$login){" + profileFields + "} }"
		vars["login"] = user
	}
	var reply struct {
		Data   struct{ Person Profile }
		Errors []struct{ Type string }
	}
	c.mu.Lock()
	generation := c.generation
	c.mu.Unlock()
	err := c.Do(ctx, "POST", "/graphql", map[string]any{"query": q, "variables": vars}, &reply)
	if err != nil {
		return p, err
	}
	p = reply.Data.Person
	if p.Login == "" {
		return p, errors.New("profile unavailable · check username and GitHub GraphQL access")
	}
	if len(reply.Errors) > 0 {
		return p, errors.New("some profile fields were withheld by GitHub")
	}
	if user == "" {
		c.mu.Lock()
		if c.generation == generation {
			c.viewer = p.Login
		}
		c.mu.Unlock()
	}
	return p, nil
}
