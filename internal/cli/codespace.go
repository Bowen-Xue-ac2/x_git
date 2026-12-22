package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"
)

func (a *App) csSession(args []string) error {
	op := args[1]
	if len(args) != 3 && !(len(args) == 4 && args[3] == "--apply") {
		return fmt.Errorf("cs %s N [--apply]", op)
	}
	r, err := a.selected("cs", args[2])
	if err != nil {
		return err
	}
	a.print("  %s · %s · %s\n", clean(r.Name), clean(r.Repo), op)
	if op == "ssh" {
		a.print("  Start if stopped · stop on SSH exit only if started here\n")
	}
	if op != "stop" {
		a.print("  Running uses compute. Stopped storage still counts.\n")
	}
	if len(args) == 3 {
		a.print("  Preview only · append --apply to submit\n")
		return nil
	}
	if a.demo || a.client.Demo {
		return errors.New("offline demo · writes and SSH disabled")
	}
	var connect func() error
	if op == "ssh" {
		if !a.TTY {
			return errors.New("SSH requires an interactive terminal")
		}
		gh, err := exec.LookPath("gh")
		if err != nil {
			return errors.New("install GitHub CLI for SSH")
		}
		if _, err = exec.LookPath("ssh"); err != nil {
			return errors.New("install OpenSSH first")
		}
		var me struct{ Login string }
		if err = a.client.Get(a.ctx, "/user", &me); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, gh, "api", "--hostname", "github.com", "user", "--jq", ".login").Output()
		if err != nil || me.Login == "" || !strings.EqualFold(strings.TrimSpace(string(out)), me.Login) {
			return errors.New("check gh auth status · gh and x_git must use the same GitHub account")
		}
		connect = func() error {
			cmd := exec.Command(gh, "codespace", "ssh", "-c", r.Name)
			cmd.Env = append(os.Environ(), "GH_HOST=github.com")
			cmd.Stdin, cmd.Stdout, cmd.Stderr = a.In, a.Out, a.Err
			return cmd.Run()
		}
	}
	// Leave Ctrl+C available to the foreground SSH process while preserving cleanup.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	go func() {
		select {
		case <-interrupts:
			cancel()
		case <-ctx.Done():
		}
	}()
	return a.manageCS(ctx, r, op, connect)
}

func (a *App) csState(ctx context.Context, r row) (string, error) {
	var v struct {
		ID          int64
		Name, State string
	}
	if err := a.client.Get(ctx, "/user/codespaces/"+esc(r.Name), &v); err != nil {
		return "", err
	}
	if v.Name != r.Name || v.ID <= 0 || fmt.Sprint(v.ID) != r.ID {
		return "", errors.New("Codespace changed · run cs again")
	}
	return v.State, nil
}

func (a *App) waitCS(ctx context.Context, r row, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		state, err := a.csState(ctx, r)
		if err != nil {
			return err
		}
		if state == want {
			a.print("  %s · %s\n", clean(r.Name), state)
			return nil
		}
		switch state {
		case "Failed", "Deleted", "Unavailable":
			return fmt.Errorf("Codespace %s", state)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *App) stopCS(ctx context.Context, r row, state string) error {
	if state == "Shutdown" {
		a.print("  Already stopped\n")
		return nil
	}
	if state != "ShuttingDown" {
		if state != "Available" && state != "Starting" {
			return fmt.Errorf("unexpected state %s", clean(state))
		}
		a.print("  Stopping %s…\n", clean(r.Name))
		if err := a.client.Do(ctx, "POST", "/user/codespaces/"+esc(r.Name)+"/stop", nil, nil); err != nil {
			return err
		}
	}
	return a.waitCS(ctx, r, "Shutdown")
}

func (a *App) manageCS(ctx context.Context, r row, op string, connect func() error) (err error) {
	defer func() {
		if err != nil {
			a.print("  Check %s with cs status N · if still running, cs stop N --apply\n", clean(r.Name))
		}
	}()
	state, err := a.csState(ctx, r)
	if err != nil {
		return err
	}
	if op == "stop" {
		return a.stopCS(ctx, r, state)
	}
	switch state {
	case "Available":
		a.print("  Already running · leaving it running\n")
	case "Shutdown":
		a.print("  Starting %s…\n", clean(r.Name))
		if err = a.client.Do(ctx, "POST", "/user/codespaces/"+esc(r.Name)+"/start", nil, nil); err != nil {
			return err
		}
		if op == "ssh" {
			defer func() {
				cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				current, e := a.csState(cleanup, r)
				if e == nil {
					e = a.stopCS(cleanup, r, current)
				}
				if e != nil {
					err = errors.Join(err, fmt.Errorf("stop unconfirmed · %w", e))
				}
			}()
		}
		if err = a.waitCS(ctx, r, "Available"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("Codespace %s · wait and refresh", clean(state))
	}
	if op == "ssh" {
		if err := ctx.Err(); err != nil {
			return err
		}
		return connect()
	}
	return nil
}
