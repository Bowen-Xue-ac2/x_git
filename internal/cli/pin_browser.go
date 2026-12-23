package cli

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed pin_browser.mjs
var pinScript string

// Only the viewer name and public repository identities cross into the
// already authenticated browser. Never inject a GitHub token or read cookies.
func (a *App) runPinBrowser(p pinPlan, save bool) error {
	if a.demo || a.client.Demo {
		return errors.New("offline demo · browser disabled")
	}
	if a.pinBrowser != nil {
		return a.pinBrowser(p, save)
	}
	bin, err := exec.LookPath("ego-browser")
	if err != nil {
		return errors.New("ego-browser required · install it and sign in to GitHub")
	}
	dir, err := os.MkdirTemp("", "xgit-pins-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	name := filepath.Base(dir)
	payload, err := json.Marshal(struct {
		Plan  pinPlan
		Save  bool
		Space string
	}{p, save, name})
	if err != nil {
		return err
	}
	// Each round runs in the same isolated task space. Browser output stays
	// private except for the fixed status codes emitted by our helper.
	round := func(ctx context.Context, file, script string) (string, error) {
		path := filepath.Join(dir, file+".mjs")
		if err := os.WriteFile(path, []byte(script), 0600); err != nil {
			return "", err
		}
		defer os.Remove(path)
		ref := filepath.ToSlash(path)
		if runtime.GOOS == "windows" {
			ref = "/" + ref
		}
		u := url.URL{Scheme: "file", Path: ref}
		literal, _ := json.Marshal(u.String())
		cmd := exec.CommandContext(ctx, bin, "nodejs", "-e", "await import("+string(literal)+")")
		// ego-browser can write its console records to stderr on Windows.
		data, err := cmd.CombinedOutput()
		return string(data), err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 100*time.Second)
	defer cancel()
	out, runErr := round(ctx, "profile", "const input="+string(payload)+";\n"+pinScript)
	if strings.Contains(out, "XG_PIN:login") {
		return errors.New("sign in to GitHub in ego-browser, then retry sync --check")
	}
	if strings.Contains(out, "XG_PIN:opened") {
		finish, stop := context.WithTimeout(context.Background(), 12*time.Second)
		defer stop()
		literal, _ := json.Marshal(name)
		if _, e := round(finish, "finish", "const task=await useTaskSpace("+string(literal)+"); await task.finish({keep:[]});"); e != nil {
			a.print("  Could not close the browser task.\n")
		}
	}
	for code, msg := range map[string]string{
		"account":   "GitHub browser account differs from x_git",
		"conflict":  "browser pins differ from your plan · reload with sync",
		"missing":   "repository missing from GitHub's pin picker · check eligibility",
		"selection": "browser selection did not match · changes not submitted",
		"ui":        "GitHub pin controls unavailable · check the profile in ego-browser",
		"uncertain": "save unconfirmed · run sync to check before retrying",
	} {
		if strings.Contains(out, "XG_PIN:"+code) {
			return errors.New(msg)
		}
	}
	if runErr != nil || !strings.Contains(out, "XG_PIN:ok") {
		return errors.New("browser did not confirm completion · check GitHub before retrying")
	}
	return nil
}
