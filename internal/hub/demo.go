package hub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type sample struct{}

func Demo() *Client {
	c := New("demo")
	c.Demo = true
	c.HTTP.Transport = sample{}
	return c
}
func (sample) RoundTrip(r *http.Request) (*http.Response, error) {
	const repo = "demo/terminal"
	const body = "package main\n\nfunc main() { println(\"hello\") }\n"
	const meta = `{"full_name":"demo/terminal","default_branch":"main","language":"Go","description":"A tiny terminal app"}`
	const issue = `{"number":7,"repository_url":"https://api.github.com/repos/demo/terminal","title":"Improve terminal colors","body":"Can we add **mint**?\n- [x] Add a [sample](https://github.com/demo/terminal/blob/main/src/main.go#L3)","created_at":"2026-02-04T01:00:00Z","labels":[{"name":"design"}],"state":"open","status":{"name":"In progress"},"user":{"login":"river"}}`
	const commit = `{"sha":"abcd1234","commit":{"message":"Add example","tree":{"sha":"root"}}}`
	if r.Body != nil {
		defer r.Body.Close()
	}
	p := strings.TrimPrefix(r.URL.Path, "/repos/"+repo)
	var data string
	status := 200
	switch p {
	case "/user":
		data = `{"login":"demo"}`
	case "/users/demo/events":
		now := time.Now().UTC()
		data = fmt.Sprintf(`[
		{"id":"2","type":"IssueCommentEvent","created_at":%q,"actor":{"login":"demo"},"repo":{"name":"demo/terminal"},"payload":{"action":"created","issue":%s,"comment":{"body":"Example **reply**"}}},
		{"id":"1","type":"PushEvent","created_at":%q,"actor":{"login":"demo"},"repo":{"name":"demo/terminal"},"payload":{"head":"abcd1234","ref":"refs/heads/main"}}
		]`, now.Format(time.RFC3339), issue, now.Add(-time.Hour).Format(time.RFC3339))
	case "/graphql":
		var days []Day
		now := time.Now().UTC()
		start := now.AddDate(0, 0, -364-int(now.Weekday()))
		activity := Activity{Commits: 484, Issues: 74, PRs: 218, Reviews: 112}
		for d, i := start, 0; !d.After(now); d, i = d.AddDate(0, 0, 1), i+1 {
			n := (i*i/13 + i*31 + i/6) % 10
			if n < 4 {
				n = 0
			} else {
				n -= 3
			}
			activity.Calendar.TotalContributions += n
			days = append(days, Day{d.Format("2006-01-02"), []string{"NONE", "FIRST_QUARTILE", "SECOND_QUARTILE", "SECOND_QUARTILE", "THIRD_QUARTILE", "FOURTH_QUARTILE", "FOURTH_QUARTILE"}[n], int(d.Weekday()), n})
			if len(days) == 7 || d.Equal(now) {
				activity.Calendar.Weeks = append(activity.Calendar.Weeks, struct{ ContributionDays []Day }{days})
				days = nil
			}
		}
		activity.Commits = activity.Calendar.TotalContributions - 404
		prof := Profile{Login: "demo", Name: "Offline example", Repositories: Count{1}, Activity: &activity}
		prof.PinnedItems.Nodes = append(prof.PinnedItems.Nodes, struct{ NameWithOwner string }{repo})
		b, _ := json.Marshal(prof)
		data = `{"data":{"person":` + string(b) + `}}`
	case "/user/repos", "/user/starred":
		data = "[" + meta + "]"
	case "":
		data = meta
	case "/commits/main", "/commits/abcd1234":
		data = commit
	case "/commits":
		data = "[" + commit + "]"
	case "/branches":
		data = `[{"name":"main"}]`
	case "/git/trees/root":
		data = `{"tree":[{"path":"src","type":"tree","sha":"src"},{"path":"main.go","mode":"100644","type":"blob","sha":"abc","size":50}]}`
		if r.URL.Query().Get("recursive") == "1" {
			data = strings.Replace(data, `"main.go"`, `"src/main.go"`, 1)
		}
	case "/git/trees/src":
		data = `{"tree":[{"path":"main.go","mode":"100644","type":"blob","sha":"abc","size":50}]}`
	case "/git/blobs/abc", "/contents/main.go", "/contents/src/main.go":
		data = fmt.Sprintf(`{"encoding":"base64","content":%q,"size":%d}`, base64.StdEncoding.EncodeToString([]byte(body)), len(body))
	case "/search/repositories":
		data = `{"items":[` + meta + `]}`
	case "/search/issues":
		data = `{"items":[` + issue + `]}`
	case "/search/code":
		data = `{"items":[{"repository":` + meta + `,"path":"src/main.go","sha":"abc"}]}`
	case "/notifications":
		data = `[{"id":"2","repository":` + meta + `,"reason":"mention","unread":true,"subject":{"type":"Issue","title":"Improve terminal colors","url":"https://api.github.com/repos/demo/terminal/issues/7"}}]`
	case "/issues", "/pulls":
		data = "[" + issue + "]"
	case "/issues/7":
		data = issue
	case "/pulls/7":
		data = `{"head":{"sha":"abcd1234","ref":"colors"},"base":{"ref":"main"},"requested_reviewers":[{"login":"demo"}]}`
	case "/issues/7/timeline":
		data = `[{"event":"labeled","actor":{"login":"river"},"label":{"name":"design"},"created_at":"2026-02-04T01:03:00Z"},{"event":"commented","user":{"login":"demo"},"body":"Sounds good.","created_at":"2026-02-04T01:15:00Z"}]`
	case "/pulls/7/comments":
		data = `[{"user":{"login":"river"},"body":"Check **contrast**.","path":"main.go","line":5,"created_at":"2026-02-04T01:10:00Z"}]`
	case "/commits/abcd1234/check-runs":
		data = `{"check_runs":[{"id":123,"name":"unit tests","status":"completed","conclusion":"success"}]}`
	case "/issues/7/comments":
		data = `[{"user":{"login":"demo"},"body":"Sounds good."}]`
	case "/actions/runs":
		data = `{"workflow_runs":[{"name":"Build","id":1,"status":"completed","conclusion":"success"}]}`
	case "/user/codespaces":
		data = `{"codespaces":[{"name":"sample","repository":` + meta + `,"state":"Shutdown"}]}`
	case "/user/codespaces/sample":
		data = `{"name":"sample","state":"Shutdown"}`
	default:
		status = 404
		data = "{}"
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(data))}, nil
}
