package ui

import "github.com/charmbracelet/lipgloss"

var (
	cPrimary = lipgloss.Color("63")  // indigo
	cAccent  = lipgloss.Color("213") // pink
	cGreen   = lipgloss.Color("42")
	cRed     = lipgloss.Color("203")
	cYellow  = lipgloss.Color("214")
	cGray    = lipgloss.Color("245")
	cDim     = lipgloss.Color("240")
	cFg      = lipgloss.Color("252")
	cWhite   = lipgloss.Color("231")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(cWhite).Background(cPrimary).Padding(0, 1)

	tabActive   = lipgloss.NewStyle().Bold(true).Foreground(cWhite).Background(cPrimary).Padding(0, 2)
	tabInactive = lipgloss.NewStyle().Foreground(cGray).Padding(0, 2)
	tabBar      = lipgloss.NewStyle().Padding(0, 0, 0, 0)

	footerStyle = lipgloss.NewStyle().Foreground(cGray).Padding(0, 1)
	helpStyle   = lipgloss.NewStyle().Foreground(cDim)

	boxStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
			BorderForeground(cPrimary).Padding(1, 2)

	panelTitle = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	label      = lipgloss.NewStyle().Foreground(cGray)
	value      = lipgloss.NewStyle().Foreground(cFg)

	okStyle   = lipgloss.NewStyle().Foreground(cGreen).Bold(true)
	badStyle  = lipgloss.NewStyle().Foreground(cRed).Bold(true)
	warnStyle = lipgloss.NewStyle().Foreground(cYellow)
	dimStyle  = lipgloss.NewStyle().Foreground(cDim)
)

// statusDot returns a colored label for a peer connection status.
func statusDot(s string) string {
	switch s {
	case "Connected":
		return okStyle.Render("● " + s)
	case "Connecting":
		return warnStyle.Render("◐ " + s)
	case "Idle":
		return dimStyle.Render("○ " + s)
	default:
		return dimStyle.Render("· " + s)
	}
}

func boolMark(b bool, yes, no string) string {
	if b {
		return okStyle.Render(yes)
	}
	return badStyle.Render(no)
}
