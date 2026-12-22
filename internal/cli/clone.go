package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// Use the user's normal Git transport and credential manager. Never pass API tokens to Git.
func (a *App) clone(args []string) error {
	if a.demo {
		return errors.New("clone unavailable offline")
	}
	repo, dest := a.here.Repo, arg(args, 1)
	if len(args) == 3 {
		repo, dest = args[1], args[2]
	}
	if len(args) > 3 || !validRepo(repo) || dest == "" {
		return errors.New("clone [OWNER/REPO] NEW_DIRECTORY")
	}
	abs, e := filepath.Abs(dest)
	if e != nil {
		return e
	}
	if _, e = os.Lstat(abs); !os.IsNotExist(e) {
		return errors.New("choose a new directory")
	}
	cmd := exec.CommandContext(a.ctx, "git", "clone", "--", "https://github.com/"+repo+".git", abs)
	cmd.Stdin = os.Stdin
	cmd.Stdout = a.Out
	cmd.Stderr = a.Err
	return cmd.Run()
}
