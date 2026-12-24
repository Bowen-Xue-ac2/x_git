package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
	"github.com/Bowen-Xue-ac2/x_work/todo"
)

// Cache only contribution counts. Pins, event text and credentials never go
// into the preview. The authenticated response owns all selectable rows.
type chartPreview struct {
	Owner  string
	Saved  time.Time
	Counts hub.Activity
}

func (a *App) chartPath() string {
	if runtime.GOOS != "windows" || a.demo || a.user == "" || a.user == "env" || !strings.EqualFold(a.user, a.cfg.Active) {
		return ""
	}
	dir, e := os.UserCacheDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "X_work", "x_git", fmt.Sprintf("%x.chart", sha256.Sum256([]byte(strings.ToLower(a.user)))))
}
func loadChart(path, owner string, now time.Time) (chartPreview, bool) {
	var v chartPreview
	if path == "" {
		return v, false
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 1<<20 {
		return v, false
	}
	plain, e := todo.OpenLocal(b)
	if e != nil {
		return v, false
	}
	defer clear(plain)
	if json.Unmarshal(plain, &v) != nil || !strings.EqualFold(owner, v.Owner) || now.Before(v.Saved) || now.Sub(v.Saved) > 15*time.Minute || len(v.Counts.Calendar.Weeks) == 0 {
		return chartPreview{}, false
	}
	return v, true
}
func saveChart(path, owner string, p hub.Profile, now time.Time) {
	if path == "" || p.Activity == nil || len(p.Activity.Calendar.Weeks) == 0 || !strings.EqualFold(owner, p.Login) {
		return
	}
	data, e := json.Marshal(chartPreview{owner, now, *p.Activity})
	if e != nil {
		return
	}
	defer clear(data)
	b, e := todo.SealLocal(data)
	if e != nil || os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".chart-")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if f.Close() == nil && e == nil {
		_ = os.Rename(f.Name(), path)
	}
}
