package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"netbird-tui-web/internal/nb"
)

const (
	headerLines = 3
	footerLines = 2
)

func (m *Model) bodyHeight() int {
	h := m.height - headerLines - footerLines
	if h < 3 {
		h = 3
	}
	return h
}

func (m *Model) setSizes() {
	if !m.ready {
		return
	}
	bh := m.bodyHeight()
	w := m.width

	m.peersTbl.SetWidth(w)
	m.profTbl.SetWidth(w)
	m.netTbl.SetWidth(w)
	m.peersTbl.SetHeight(bh - 1)
	m.profTbl.SetHeight(bh - 1)
	m.netTbl.SetHeight(bh - 1)

	peerFixed := 13 + 16 + 8 + 8 + 10 + 10 + 6
	peerW := max(14, w-peerFixed-4)
	m.peersTbl.SetColumns([]table.Column{
		{Title: "STATUS", Width: 13}, {Title: "PEER", Width: peerW}, {Title: "IP", Width: 16},
		{Title: "CONN", Width: 8}, {Title: "PING", Width: 8}, {Title: "RX", Width: 10},
		{Title: "TX", Width: 10}, {Title: "SEEN", Width: 6},
	})

	nameW := max(10, w-8-4)
	m.profTbl.SetColumns([]table.Column{{Title: "ACTIVE", Width: 8}, {Title: "NAME", Width: nameW}})

	idW := max(10, w-12-22-4)
	m.netTbl.SetColumns([]table.Column{{Title: "STATUS", Width: 12}, {Title: "NETWORK", Width: 22}, {Title: "ID", Width: idW}})

	m.eventsVP.Width = w - 2
	m.eventsVP.Height = bh - 1
	m.logVP.Width = w - 2
	m.logVP.Height = bh - 1
}

// --- row refresh -----------------------------------------------------------

func (m *Model) refreshPeerRows() {
	if m.status == nil {
		m.peersTbl.SetRows(nil)
		return
	}
	rows := make([]table.Row, 0, len(m.status.Peers.Details))
	for _, p := range m.status.Peers.Details {
		conn := p.ConnectionType
		if conn == "" {
			conn = "-"
		}
		rows = append(rows, table.Row{
			statusDot(p.Status),
			truncate(p.Host(), 24),
			p.NetbirdIP,
			conn,
			dur(p.Latency),
			humanBytes(p.TransferRx),
			humanBytes(p.TransferTx),
			relTime(p.LastHandshake),
		})
	}
	m.peersTbl.SetRows(rows)
}

func (m *Model) refreshProfileRows() {
	rows := make([]table.Row, 0, len(m.profiles))
	for _, p := range m.profiles {
		mark := dimStyle.Render("  ")
		if p.Active {
			mark = okStyle.Render(" ●")
		}
		rows = append(rows, table.Row{mark, p.Name})
	}
	m.profTbl.SetRows(rows)
}

func (m *Model) refreshNetworkRows() {
	rows := make([]table.Row, 0, len(m.networks))
	for _, n := range m.networks {
		st := dimStyle.Render(n.Status)
		if n.Selected() {
			st = okStyle.Render(n.Status)
		}
		rows = append(rows, table.Row{st, n.Network, n.ID})
	}
	m.netTbl.SetRows(rows)
}

func (m *Model) refreshEvents() {
	if m.status == nil || len(m.status.Events) == 0 {
		m.eventsVP.SetContent(dimStyle.Render("No recent events."))
		return
	}
	var b strings.Builder
	ev := m.status.Events
	for i := len(ev) - 1; i >= 0; i-- { // newest first
		e := ev[i]
		sev := e.Severity
		switch strings.ToUpper(e.Severity) {
		case "ERROR", "CRITICAL":
			sev = badStyle.Render(sev)
		case "WARNING":
			sev = warnStyle.Render(sev)
		default:
			sev = dimStyle.Render(sev)
		}
		fmt.Fprintf(&b, "%s  %s  %s\n", dimStyle.Render(e.Timestamp.Format("01-02 15:04:05")), sev, e.Message)
		if net := e.Metadata["network"]; net != "" {
			fmt.Fprintf(&b, "        %s %s\n", label.Render("network:"), net)
		}
		if id := e.Metadata["id"]; id != "" {
			fmt.Fprintf(&b, "        %s %s\n", label.Render("id:"), id)
		}
		b.WriteString("\n")
	}
	m.eventsVP.SetContent(strings.TrimRight(b.String(), "\n"))
}

// --- view ------------------------------------------------------------------

func (m Model) View() string {
	if !m.ready {
		return "Loading NetBird TUI…"
	}
	header := m.renderHeader()
	footer := m.renderFooter()

	var body string
	switch {
	case m.form.active:
		body = lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, m.renderForm())
	case m.confirm.active:
		body = lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, m.renderConfirm())
	default:
		body = m.renderBody()
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	title := titleStyle.Render("NetBird TUI")
	info := fmt.Sprintf("  %s   %s   %s",
		m.connState(),
		label.Render("profile:")+" "+value.Render(orDash(m.activeProfileName())),
		label.Render("ip:")+" "+value.Render(m.selfIP()),
	)
	top := lipgloss.JoinHorizontal(lipgloss.Center, title, info)

	var tabs []string
	for i, name := range tabNames {
		lbl := fmt.Sprintf("%d %s", i+1, name)
		if tab(i) == m.active {
			tabs = append(tabs, tabActive.Render(lbl))
		} else {
			tabs = append(tabs, tabInactive.Render(lbl))
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, top, tabBar.Render(lipgloss.JoinHorizontal(lipgloss.Left, tabs...)), "")
}

func (m Model) renderBody() string {
	switch m.active {
	case tabDash:
		return m.renderDashboard()
	case tabPeers:
		return m.peersTbl.View()
	case tabProfiles:
		return m.profTbl.View()
	case tabNetworks:
		return m.netTbl.View()
	case tabEvents:
		return m.eventsVP.View()
	case tabLog:
		if len(m.logLines) == 0 {
			return dimStyle.Render("No commands run yet. Actions and their output appear here.")
		}
		return m.logVP.View()
	}
	return ""
}

func (m Model) renderDashboard() string {
	if m.status == nil {
		if m.statusErr != nil {
			return badStyle.Render("Cannot reach the NetBird daemon:") + "\n\n" +
				value.Render(m.statusErr.Error()) + "\n\n" +
				dimStyle.Render("Is the netbird service running?  (netbird service status)")
		}
		return dimStyle.Render("Loading status…")
	}
	s := m.status

	left := []string{
		panelTitle.Render("Connection"),
		kv("State", m.connState()),
		kv("Management", connLine(s.Management)),
		kv("Signal", connLine(s.Signal)),
		kv("Relays", fmt.Sprintf("%d/%d available", s.Relays.Available, s.Relays.Total)),
		kv("Peers", fmt.Sprintf("%s / %d connected", okStyle.Render(fmt.Sprint(s.Peers.Connected)), s.Peers.Total)),
	}
	right := []string{
		panelTitle.Render("This device"),
		kv("NetBird IP", orDash(s.NetbirdIP)),
		kv("IPv6", truncate(orDash(s.NetbirdIPv6), 34)),
		kv("FQDN", truncate(orDash(s.FQDN), 34)),
		kv("Interface", ifaceKind(s.UsesKernelInterface)+fmt.Sprintf("  (wg %d)", s.WireguardPort)),
		kv("Profile", orDash(s.ProfileName)),
		kv("Version", fmt.Sprintf("cli %s / daemon %s", s.CLIVersion, s.DaemonVersion)),
	}

	colW := max(30, (m.width-4)/2)
	lb := lipgloss.NewStyle().Width(colW).Render(strings.Join(left, "\n"))
	rb := lipgloss.NewStyle().Width(colW).Render(strings.Join(right, "\n"))
	grid := lipgloss.JoinHorizontal(lipgloss.Top, lb, rb)

	var extra string
	if s.Management.Error != "" {
		extra = "\n\n" + warnStyle.Render("Management: ") + dimStyle.Render(firstLine(s.Management.Error))
	}
	return grid + "\n\n" + m.renderURLBox(s.Management.URL) + extra
}

func (m Model) renderURLBox(current string) string {
	urls := m.urls()
	var b strings.Builder
	b.WriteString(panelTitle.Render("Management URLs") +
		dimStyle.Render("   ↑↓ select · enter connect · a add · x remove") + "\n")
	if len(urls) == 0 {
		b.WriteString(dimStyle.Render("  none saved yet — press a to add one, or C to connect"))
		return boxStyle.Width(min(m.width-2, 100)).Render(b.String())
	}
	sel := m.clampSel()
	maxW := max(20, m.width-10)
	selStyle := lipgloss.NewStyle().Foreground(cWhite).Background(cPrimary)
	for i, u := range urls {
		line := truncate(u, maxW)
		tag := ""
		if u == current && current != "" {
			tag = okStyle.Render("  (current)")
		}
		if i == sel {
			b.WriteString(selStyle.Render("› "+line) + tag + "\n")
		} else {
			b.WriteString(dimStyle.Render("  "+line) + tag + "\n")
		}
	}
	return boxStyle.Width(min(m.width-2, 100)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderFooter() string {
	var status string
	switch {
	case m.busy:
		status = m.spin.View() + " " + warnStyle.Render(m.busyMsg)
	case m.notice != "":
		status = m.notice
	default:
		status = dimStyle.Render("ready")
	}
	sudo := dimStyle.Render("sudo:off")
	if m.r.Sudo {
		sudo = okStyle.Render("sudo:on")
	}
	line1 := footerStyle.Render(status) + "   " + sudo

	help := "1-6/tab switch · c connect · C key/SSO · d down · r refresh · ^s sudo · q quit"
	switch m.active {
	case tabDash:
		help = "↑↓ select url · enter connect · a add url · x remove   |   " + help
	case tabProfiles:
		help = "enter select · a add · R rename · x remove   |   " + help
	case tabNetworks:
		help = "enter/s toggle select   |   " + help
	}
	return lipgloss.JoinVertical(lipgloss.Left, line1, helpStyle.Render(truncate(help, max(10, m.width-2))))
}

func (m Model) renderForm() string {
	var b strings.Builder
	b.WriteString(panelTitle.Render(m.form.title) + "\n\n")
	for i, in := range m.form.inputs {
		b.WriteString(label.Render(m.form.labels[i]) + "\n")
		b.WriteString(in.View() + "\n\n")
	}
	b.WriteString(helpStyle.Render("enter: submit · tab: next field · esc: cancel"))
	return boxStyle.Width(min(60, m.width-4)).Render(b.String())
}

func (m Model) renderConfirm() string {
	body := warnStyle.Render("⚠  "+m.confirm.prompt) + "\n\n" + helpStyle.Render("y: yes · n/esc: no")
	return boxStyle.Width(min(60, m.width-4)).Render(body)
}

// --- small helpers ---------------------------------------------------------

func (m Model) connState() string {
	if m.status == nil {
		if m.statusErr != nil {
			return badStyle.Render("DAEMON DOWN")
		}
		return dimStyle.Render("…")
	}
	if m.status.Management.Connected {
		return okStyle.Render("CONNECTED")
	}
	return badStyle.Render("DISCONNECTED")
}

func (m Model) selfIP() string {
	if m.status == nil || m.status.NetbirdIP == "" {
		return "-"
	}
	return m.status.NetbirdIP
}

func connLine(c nb.ConnState) string {
	if c.Connected {
		return okStyle.Render("connected") + "  " + dimStyle.Render(truncate(c.URL, 30))
	}
	return badStyle.Render("down") + "  " + dimStyle.Render(truncate(c.URL, 30))
}

func kv(k, v string) string {
	return label.Render(fmt.Sprintf("%-12s", k)) + "  " + value.Render(v)
}

func ifaceKind(kernel bool) string {
	if kernel {
		return "Kernel"
	}
	return "Userspace"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
