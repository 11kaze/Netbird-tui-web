// Package nb is a thin wrapper around the NetBird CLI (`netbird`). It shells out
// to the binary and parses its output, so the TUI never re-implements NetBird
// logic or stores NetBird secrets itself (setup keys go straight to
// `netbird login`, which persists them in the daemon's own profile store).
package nb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Runner invokes the netbird CLI.
type Runner struct {
	Bin        string // path to the netbird binary
	DaemonAddr string // optional --daemon-addr value
	Sudo       bool   // prefix privileged commands with sudo

	// Tee, when set, also receives action output as it is produced. SSO logins
	// print a URL and then block, so callers need it before the command ends.
	Tee io.Writer
}

func New(bin, daemonAddr string, sudo bool) *Runner {
	if bin == "" {
		bin = "netbird"
	}
	return &Runner{Bin: bin, DaemonAddr: daemonAddr, Sudo: sudo}
}

func (r *Runner) globalArgs() []string {
	if r.DaemonAddr != "" {
		return []string{"--daemon-addr", r.DaemonAddr}
	}
	return nil
}

// exec runs the CLI. When privileged and Sudo is set (and we are not already
// root) the call is prefixed with sudo. When combine is true, stderr is folded
// into the returned output (useful for action logs); otherwise stderr is only
// attached to the error.
func (r *Runner) exec(ctx context.Context, combine, privileged bool, a ...string) (string, error) {
	args := append(r.globalArgs(), a...)
	name := r.Bin
	if privileged && r.Sudo && os.Geteuid() != 0 {
		args = append([]string{r.Bin}, args...)
		name = "sudo"
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second // don't hang on inherited pipes after cancel
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	if combine {
		if r.Tee != nil {
			cmd.Stdout = io.MultiWriter(&out, r.Tee)
		}
		cmd.Stderr = cmd.Stdout
	} else {
		cmd.Stderr = &errb
	}
	err := cmd.Run()
	if err != nil && !combine && errb.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.String(), err
}

// --- read-only queries -----------------------------------------------------

func (r *Runner) Status(ctx context.Context) (*Status, error) {
	out, err := r.exec(ctx, false, false, "status", "--json")
	if err != nil {
		return nil, err
	}
	var s Status
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		return nil, fmt.Errorf("parse status: %w", err)
	}
	return &s, nil
}

func (r *Runner) Profiles(ctx context.Context) ([]Profile, error) {
	out, err := r.exec(ctx, false, false, "profile", "list")
	if err != nil {
		return nil, err
	}
	return parseProfiles(out), nil
}

func (r *Runner) Networks(ctx context.Context) ([]Network, error) {
	out, err := r.exec(ctx, false, false, "networks", "list")
	if err != nil {
		return nil, err
	}
	return parseNetworks(out), nil
}

func (r *Runner) Version(ctx context.Context) (string, error) {
	out, err := r.exec(ctx, false, false, "version")
	return strings.TrimSpace(out), err
}

// --- actions (privileged) --------------------------------------------------

// Up brings the interface up using the active profile's saved config.
func (r *Runner) Up(ctx context.Context) (string, error) {
	return r.exec(ctx, true, true, "up")
}

// Down disconnects.
func (r *Runner) Down(ctx context.Context) (string, error) {
	return r.exec(ctx, true, true, "down")
}

// Login authenticates. An empty setupKey means SSO (the CLI prints a URL).
// An empty profile uses the last-used profile.
func (r *Runner) Login(ctx context.Context, mgmtURL, setupKey, profile string) (string, error) {
	args := []string{"login"}
	if profile != "" {
		args = append(args, "--profile", profile)
	}
	if mgmtURL != "" {
		args = append(args, "--management-url", mgmtURL)
	}
	if setupKey != "" {
		args = append(args, "--setup-key", setupKey)
	} else {
		args = append(args, "--no-browser")
	}
	return r.exec(ctx, true, true, args...)
}

func (r *Runner) ProfileSelect(ctx context.Context, name string) (string, error) {
	return r.exec(ctx, true, true, "profile", "select", name)
}

func (r *Runner) ProfileAdd(ctx context.Context, name string) (string, error) {
	return r.exec(ctx, true, true, "profile", "add", name)
}

func (r *Runner) ProfileRemove(ctx context.Context, name string) (string, error) {
	return r.exec(ctx, true, true, "profile", "remove", name)
}

func (r *Runner) ProfileRename(ctx context.Context, oldName, newName string) (string, error) {
	return r.exec(ctx, true, true, "profile", "rename", oldName, newName)
}

// NetworkSelect adds one network to the selection. Without --append the CLI
// replaces the selection, silently deselecting every other network.
func (r *Runner) NetworkSelect(ctx context.Context, id string) (string, error) {
	return r.exec(ctx, true, true, "networks", "select", "--append", id)
}

func (r *Runner) NetworkDeselect(ctx context.Context, id string) (string, error) {
	return r.exec(ctx, true, true, "networks", "deselect", id)
}

// DefaultTimeout for read-only queries.
const DefaultTimeout = 8 * time.Second
