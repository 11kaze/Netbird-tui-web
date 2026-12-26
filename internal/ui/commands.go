package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"netbird-tui-web/internal/nb"
)

// --- messages --------------------------------------------------------------

type statusMsg struct {
	s   *nb.Status
	err error
}

type profilesMsg struct {
	ps  []nb.Profile
	err error
}

type networksMsg struct {
	ns  []nb.Network
	err error
}

// actionMsg is the result of a mutating command (up/down/select/...).
type actionMsg struct {
	title string
	out   string
	err   error
}

type pollMsg struct{}

// --- command wrappers ------------------------------------------------------

func fetchStatus(r *nb.Runner) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), nb.DefaultTimeout)
		defer cancel()
		s, err := r.Status(ctx)
		return statusMsg{s: s, err: err}
	}
}

func fetchProfiles(r *nb.Runner) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), nb.DefaultTimeout)
		defer cancel()
		ps, err := r.Profiles(ctx)
		return profilesMsg{ps: ps, err: err}
	}
}

func fetchNetworks(r *nb.Runner) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), nb.DefaultTimeout)
		defer cancel()
		ns, err := r.Networks(ctx)
		return networksMsg{ns: ns, err: err}
	}
}

// action runs a mutating netbird call (no timeout: `up` can take a while) and
// reports the combined output back as an actionMsg.
func action(title string, fn func(context.Context) (string, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		out, err := fn(ctx)
		return actionMsg{title: title, out: out, err: err}
	}
}

func poll() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return pollMsg{} })
}
