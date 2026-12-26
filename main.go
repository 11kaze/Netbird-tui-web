// Command nbtui is a terminal UI (and, with --web, a local browser UI) for the NetBird CLI: connect/disconnect,
// switch and manage profiles, view peers, networks and events — a friendly
// front-end over the `netbird` command. It stores no NetBird secrets itself;
// setup keys are passed straight to `netbird login`.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
	"netbird-tui-web/internal/nb"
	"netbird-tui-web/internal/ui"
	"netbird-tui-web/internal/web"
)

var version = "dev"

func main() {
	bin := flag.String("netbird", "netbird", "path to the netbird binary")
	daemon := flag.String("daemon-addr", "", "netbird daemon address (optional, e.g. unix:///var/run/netbird.sock)")
	sudo := flag.Bool("sudo", false, "prefix privileged commands (up/down/login/profile/networks) with sudo")
	webUI := flag.Bool("web", false, "open the graphical UI in your browser instead of the terminal UI")
	listen := flag.String("listen", "127.0.0.1:7600", "loopback address for --web")
	noOpen := flag.Bool("no-open", false, "with --web, print the link without opening a browser")
	showVer := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVer {
		fmt.Println("nbtui", version)
		return
	}

	if _, err := exec.LookPath(*bin); err != nil {
		fmt.Fprintf(os.Stderr, "netbird CLI not found (%q): %v\n", *bin, err)
		fmt.Fprintln(os.Stderr, "Install NetBird or pass --netbird /path/to/netbird")
		os.Exit(1)
	}

	r := nb.New(*bin, *daemon, *sudo)
	if *webUI {
		if err := web.Run(r, *listen, version, !*noOpen); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	p := tea.NewProgram(ui.New(r), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
