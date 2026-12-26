package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"netbird-tui-web/internal/nb"
	"netbird-tui-web/internal/store"
)

type tab int

const (
	tabDash tab = iota
	tabPeers
	tabProfiles
	tabNetworks
	tabEvents
	tabLog
	tabCount
)

var tabNames = []string{"Dashboard", "Peers", "Profiles", "Networks", "Events", "Log"}

type formKind int

const (
	formConnect formKind = iota
	formProfileAdd
	formProfileRename
	formAddURL
)

type formState struct {
	active bool
	kind   formKind
	title  string
	labels []string
	inputs []textinput.Model
	focus  int
	ctx    string // e.g. the old name for rename
}

type confirmState struct {
	active bool
	prompt string
	onYes  tea.Cmd
}

// Model is the root Bubble Tea model.
type Model struct {
	r       *nb.Runner
	store   *store.Store
	width   int
	height  int
	active  tab
	dashSel int // selected management URL on the dashboard

	status    *nb.Status
	statusErr error
	profiles  []nb.Profile
	networks  []nb.Network

	peersTbl table.Model
	profTbl  table.Model
	netTbl   table.Model
	eventsVP viewport.Model
	logVP    viewport.Model

	logLines []string
	spin     spinner.Model
	busy     bool
	busyMsg  string
	notice   string // transient status line (last action/error)

	form    formState
	confirm confirmState
	ready   bool
}

func New(r *nb.Runner) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(cAccent)

	mk := func(cols []table.Column) table.Model {
		t := table.New(table.WithColumns(cols), table.WithFocused(true), table.WithHeight(10))
		st := table.DefaultStyles()
		st.Header = st.Header.BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(cDim).BorderBottom(true).Bold(true).Foreground(cGray)
		st.Selected = st.Selected.Foreground(cWhite).Background(cPrimary).Bold(true)
		t.SetStyles(st)
		return t
	}

	m := Model{
		r:        r,
		store:    store.Load(),
		spin:     sp,
		peersTbl: mk([]table.Column{{Title: "STATUS", Width: 13}, {Title: "PEER", Width: 24}, {Title: "IP", Width: 16}, {Title: "CONN", Width: 8}, {Title: "PING", Width: 8}, {Title: "RX", Width: 10}, {Title: "TX", Width: 10}, {Title: "SEEN", Width: 6}}),
		profTbl:  mk([]table.Column{{Title: "ACTIVE", Width: 8}, {Title: "NAME", Width: 30}}),
		netTbl:   mk([]table.Column{{Title: "STATUS", Width: 12}, {Title: "NETWORK", Width: 22}, {Title: "ID", Width: 30}}),
		eventsVP: viewport.New(80, 10),
		logVP:    viewport.New(80, 10),
	}
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spin.Tick,
		fetchStatus(m.r),
		fetchProfiles(m.r),
		fetchNetworks(m.r),
		poll(),
	)
}

func (m Model) activeProfileName() string {
	for _, p := range m.profiles {
		if p.Active {
			return p.Name
		}
	}
	if m.status != nil {
		return m.status.ProfileName
	}
	return ""
}

func (m *Model) logf(title, out string, err error) {
	ts := time.Now().Format("15:04:05")
	head := fmt.Sprintf("%s  %s", ts, title)
	if err != nil {
		head += "  [FAILED: " + err.Error() + "]"
	} else {
		head += "  [ok]"
	}
	m.logLines = append(m.logLines, head)
	for _, ln := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.TrimSpace(ln) != "" {
			m.logLines = append(m.logLines, "    "+ln)
		}
	}
	if len(m.logLines) > 800 {
		m.logLines = m.logLines[len(m.logLines)-800:]
	}
	m.logVP.SetContent(strings.Join(m.logLines, "\n"))
	m.logVP.GotoBottom()
}

// Update is the central event handler.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		m.setSizes()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case pollMsg:
		cmds := []tea.Cmd{poll()}
		if !m.busy {
			cmds = append(cmds, fetchStatus(m.r))
		}
		return m, tea.Batch(cmds...)

	case statusMsg:
		m.status, m.statusErr = msg.s, msg.err
		if msg.s != nil && m.store != nil && msg.s.Management.URL != "" {
			if m.store.AddURL(msg.s.Management.URL) {
				_ = m.store.Save()
			}
		}
		m.refreshPeerRows()
		m.refreshEvents()
		return m, nil

	case profilesMsg:
		if msg.err == nil {
			m.profiles = msg.ps
			m.refreshProfileRows()
		}
		return m, nil

	case networksMsg:
		if msg.err == nil {
			m.networks = msg.ns
			m.refreshNetworkRows()
		}
		return m, nil

	case actionMsg:
		m.busy = false
		m.busyMsg = ""
		m.logf(msg.title, msg.out, msg.err)
		if msg.err != nil {
			m.notice = badStyle.Render("✗ " + msg.title + ": " + firstLine(msg.err.Error()))
		} else {
			m.notice = okStyle.Render("✓ " + msg.title)
		}
		return m, tea.Batch(fetchStatus(m.r), fetchProfiles(m.r), fetchNetworks(m.r))

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Modal input takes precedence.
	if m.form.active {
		return m.updateForm(msg)
	}
	if m.confirm.active {
		switch msg.String() {
		case "y", "Y", "enter":
			cmd := m.confirm.onYes
			m.confirm = confirmState{}
			m.busy = true
			return m, cmd
		case "n", "N", "esc", "q":
			m.confirm = confirmState{}
			return m, nil
		}
		return m, nil
	}

	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "tab":
		m.active = (m.active + 1) % tabCount
		return m, nil
	case "shift+tab":
		m.active = (m.active + tabCount - 1) % tabCount
		return m, nil
	case "1", "2", "3", "4", "5", "6":
		m.active = tab(msg.String()[0] - '1')
		return m, nil
	case "r":
		m.notice = dimStyle.Render("refreshing…")
		return m, tea.Batch(fetchStatus(m.r), fetchProfiles(m.r), fetchNetworks(m.r))
	case "c":
		m.busy, m.busyMsg = true, "Connecting…"
		return m, action("up", m.r.Up)
	case "C":
		m.openConnectForm("")
		return m, textinput.Blink
	case "d":
		m.confirm = confirmState{active: true, prompt: "Disconnect NetBird (netbird down)?",
			onYes: actionBusy("down", m.r.Down, &m)}
		return m, nil
	case "ctrl+s":
		m.r.Sudo = !m.r.Sudo
		return m, nil
	}

	// Per-tab action keys.
	switch m.active {
	case tabDash:
		if cmd, handled := m.dashKey(msg); handled {
			return m, cmd
		}
	case tabProfiles:
		if cmd, handled := m.profileKey(msg); handled {
			return m, cmd
		}
	case tabNetworks:
		if cmd, handled := m.networkKey(msg); handled {
			return m, cmd
		}
	}

	// Fall through: navigation to the active component.
	return m.routeNav(msg)
}

func (m *Model) dashKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	urls := m.urls()
	switch msg.String() {
	case "up", "k":
		if m.dashSel > 0 {
			m.dashSel--
		}
		return nil, true
	case "down", "j":
		if m.dashSel < len(urls)-1 {
			m.dashSel++
		}
		return nil, true
	case "a":
		m.openAddURLForm()
		return textinput.Blink, true
	case "enter":
		if len(urls) > 0 {
			m.openConnectForm(urls[m.clampSel()])
			return textinput.Blink, true
		}
		return nil, true
	case "x":
		if len(urls) > 0 && m.store != nil {
			m.store.RemoveURL(urls[m.clampSel()])
			_ = m.store.Save()
			if m.dashSel >= len(m.urls()) {
				m.dashSel = max(0, len(m.urls())-1)
			}
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) urls() []string {
	if m.store == nil {
		return nil
	}
	return m.store.Cfg.ManagementURLs
}

func (m *Model) clampSel() int {
	n := len(m.urls())
	if n == 0 {
		return 0
	}
	if m.dashSel < 0 {
		return 0
	}
	if m.dashSel >= n {
		return n - 1
	}
	return m.dashSel
}

func (m *Model) profileKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "enter": // select
		if name, ok := m.selectedProfile(); ok {
			m.busy, m.busyMsg = true, "Switching profile…"
			return action("profile select "+name, func(ctx context.Context) (string, error) {
				return m.r.ProfileSelect(ctx, name)
			}), true
		}
	case "a":
		m.formAddProfile()
		return textinput.Blink, true
	case "R":
		if name, ok := m.selectedProfile(); ok {
			m.formRenameProfile(name)
			return textinput.Blink, true
		}
	case "x":
		if name, ok := m.selectedProfile(); ok {
			m.confirm = confirmState{active: true, prompt: "Remove profile \"" + name + "\"?",
				onYes: action("profile remove "+name, func(ctx context.Context) (string, error) {
					return m.r.ProfileRemove(ctx, name)
				})}
			return nil, true
		}
	}
	return nil, false
}

func (m *Model) networkKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "enter", "s": // toggle select/deselect
		if n, ok := m.selectedNetwork(); ok {
			m.busy = true
			if n.Selected() {
				m.busyMsg = "Deselecting…"
				return action("networks deselect "+n.ID, func(ctx context.Context) (string, error) {
					return m.r.NetworkDeselect(ctx, n.ID)
				}), true
			}
			m.busyMsg = "Selecting…"
			return action("networks select "+n.ID, func(ctx context.Context) (string, error) {
				return m.r.NetworkSelect(ctx, n.ID)
			}), true
		}
	}
	return nil, false
}

func (m Model) routeNav(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.active {
	case tabPeers:
		m.peersTbl, cmd = m.peersTbl.Update(msg)
	case tabProfiles:
		m.profTbl, cmd = m.profTbl.Update(msg)
	case tabNetworks:
		m.netTbl, cmd = m.netTbl.Update(msg)
	case tabEvents:
		m.eventsVP, cmd = m.eventsVP.Update(msg)
	case tabLog:
		m.logVP, cmd = m.logVP.Update(msg)
	}
	return m, cmd
}

func (m *Model) selectedProfile() (string, bool) {
	row := m.profTbl.SelectedRow()
	if len(row) < 2 {
		return "", false
	}
	return row[1], true
}

func (m *Model) selectedNetwork() (nb.Network, bool) {
	i := m.netTbl.Cursor()
	if i < 0 || i >= len(m.networks) {
		return nb.Network{}, false
	}
	return m.networks[i], true
}

// --- forms -----------------------------------------------------------------

func newInput(placeholder, val string, password bool) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = 512
	ti.Width = 48
	ti.Prompt = "  "
	if val != "" {
		ti.SetValue(val)
	}
	if password {
		ti.EchoMode = textinput.EchoPassword
	}
	return ti
}

func (m *Model) openConnectForm(prefill string) {
	url := prefill
	if url == "" && m.status != nil && m.status.Management.URL != "" {
		url = m.status.Management.URL
	}
	in0 := newInput("https://api.netbird.io:443", url, false)
	in0.Focus()
	in1 := newInput("(leave empty for SSO browser login)", "", true)
	m.form = formState{
		active: true, kind: formConnect,
		title:  "Connect — profile: " + m.activeProfileName(),
		labels: []string{"Management URL", "Setup key"},
		inputs: []textinput.Model{in0, in1},
	}
}

func (m *Model) openAddURLForm() {
	in := newInput("https://host:443", "", false)
	in.Focus()
	m.form = formState{active: true, kind: formAddURL, title: "Add management URL",
		labels: []string{"Management URL"}, inputs: []textinput.Model{in}}
}

func (m *Model) formAddProfile() {
	in := newInput("profile name", "", false)
	in.Focus()
	m.form = formState{active: true, kind: formProfileAdd, title: "Add profile",
		labels: []string{"Name"}, inputs: []textinput.Model{in}}
}

func (m *Model) formRenameProfile(old string) {
	in := newInput("new name", old, false)
	in.Focus()
	m.form = formState{active: true, kind: formProfileRename, title: "Rename profile \"" + old + "\"",
		labels: []string{"New name"}, inputs: []textinput.Model{in}, ctx: old}
}

func (m Model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.form = formState{}
		return m, nil
	case "tab", "shift+tab", "up", "down":
		m.form.inputs[m.form.focus].Blur()
		if msg.String() == "up" || msg.String() == "shift+tab" {
			m.form.focus = (m.form.focus + len(m.form.inputs) - 1) % len(m.form.inputs)
		} else {
			m.form.focus = (m.form.focus + 1) % len(m.form.inputs)
		}
		return m, m.form.inputs[m.form.focus].Focus()
	case "enter":
		if m.form.focus < len(m.form.inputs)-1 {
			m.form.inputs[m.form.focus].Blur()
			m.form.focus++
			return m, m.form.inputs[m.form.focus].Focus()
		}
		return m.submitForm()
	}
	var cmd tea.Cmd
	m.form.inputs[m.form.focus], cmd = m.form.inputs[m.form.focus].Update(msg)
	return m, cmd
}

func (m Model) submitForm() (tea.Model, tea.Cmd) {
	kind := m.form.kind
	vals := make([]string, len(m.form.inputs))
	for i := range m.form.inputs {
		vals[i] = strings.TrimSpace(m.form.inputs[i].Value())
	}
	ctx := m.form.ctx
	prof := m.activeProfileName()
	m.form = formState{}

	switch kind {
	case formConnect:
		url, key := vals[0], vals[1]
		if url != "" && m.store != nil {
			if m.store.AddURL(url) {
				_ = m.store.Save()
			}
		}
		m.busy, m.busyMsg = true, "Connecting…"
		return m, action("connect", func(c context.Context) (string, error) {
			var sb strings.Builder
			if key != "" || url != "" {
				o, e := m.r.Login(c, url, key, prof)
				sb.WriteString(o)
				if e != nil {
					return sb.String(), e
				}
			}
			o, e := m.r.Up(c)
			sb.WriteString(o)
			return sb.String(), e
		})
	case formProfileAdd:
		if vals[0] == "" {
			return m, nil
		}
		name := vals[0]
		m.busy, m.busyMsg = true, "Adding profile…"
		return m, action("profile add "+name, func(c context.Context) (string, error) {
			return m.r.ProfileAdd(c, name)
		})
	case formProfileRename:
		if vals[0] == "" {
			return m, nil
		}
		newName := vals[0]
		m.busy, m.busyMsg = true, "Renaming profile…"
		return m, action("profile rename "+ctx+" "+newName, func(c context.Context) (string, error) {
			return m.r.ProfileRename(c, ctx, newName)
		})
	case formAddURL:
		if vals[0] == "" {
			return m, nil
		}
		if m.store != nil {
			m.store.AddURL(vals[0])
			_ = m.store.Save()
		}
		m.dashSel = 0
		m.notice = okStyle.Render("✓ saved " + vals[0])
		return m, nil
	}
	return m, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// actionBusy is a helper so a confirm command sets busy via its own closure.
func actionBusy(title string, fn func(context.Context) (string, error), _ *Model) tea.Cmd {
	return action(title, fn)
}
