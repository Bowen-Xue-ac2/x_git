package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bowen-Xue-ac2/x_git/internal/hub"
)

func TestChartPreviewAccountAndExpiry(t *testing.T) {
	var p hub.Profile
	if e := json.Unmarshal([]byte(`{"login":"demo","bio":"do not cache","activity":{"commits":5,"calendar":{"weeks":[{"contributionDays":[{"date":"2026-12-01"}]}]}}}`), &p); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "chart")
	now := time.Now()
	saveChart(path, "demo", p, now)
	if c, ok := loadChart(path, "demo", now.Add(time.Minute)); !ok || c.Counts.Commits != 5 {
		t.Fatal("missing preview")
	}
	if _, ok := loadChart(path, "second", now); ok {
		t.Fatal("wrong account")
	}
	if _, ok := loadChart(path, "demo", now.Add(16*time.Minute)); ok {
		t.Fatal("stale")
	}
	data, e := os.ReadFile(path)
	if e != nil || bytes.Contains(data, []byte(p.Bio)) {
		t.Fatal("profile text in preview")
	}
	if e := os.WriteFile(path, []byte("bad"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, ok := loadChart(path, "demo", now); ok {
		t.Fatal("malformed preview")
	}
}
