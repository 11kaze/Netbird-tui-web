# Netbird-tui-web

A terminal and graphical UI for NetBird. The command is `nbtui`.

A single-binary, cross-platform **TUI front-end for the NetBird CLI**. It wraps
the `netbird` command so connecting, switching accounts (profiles), and seeing
what's going on is a few keystrokes instead of remembering flags.

It does **not** reimplement NetBird or store NetBird secrets. Profiles are
NetBird's own native profiles (`netbird profile ...`), and setup keys you type in
the Connect dialog are passed straight to `netbird login`, which persists them in
the daemon's profile store — nothing is written by this tool.

```
┌ NetBird TUI ─ CONNECTED  profile: default  ip: 100.64.0.1/16 ────┐
│ 1 Dashboard  2 Peers  3 Profiles  4 Networks  5 Events  6 Log     │
│                                                                   │
│ Connection                      This device                       │
│ State       CONNECTED           NetBird IP   100.64.0.1/16        │
│ Management  connected  …:443     FQDN        me.netbird.self...    │
│ Peers       12 / 33 connected    Interface   Kernel  (wg 51820)   │
│ ...                                                                │
└───────────────────────────────────────────────────────────────── ┘
 ✓ connect      sudo:off
 1-6/tab switch · c connect · C key/SSO · d down · r refresh · ^s sudo · q quit
```

## Setup

**Everyone needs NetBird first.** `nbtui` controls NetBird but does not include it.
[Install NetBird](https://docs.netbird.io/get-started/install), then check that its
service is running:

```bash
netbird status
```

### Use it

Download the file for your system from the
[latest release](https://github.com/11kaze/Netbird-tui-web/releases/latest). Go is not required.

| System | File |
|---|---|
| Linux, Intel/AMD | `nbtui_linux_amd64` |
| Linux, ARM | `nbtui_linux_arm64` |
| macOS, Intel | `nbtui_darwin_amd64` |
| macOS, Apple silicon | `nbtui_darwin_arm64` |
| Windows, Intel/AMD | `nbtui_windows_amd64.exe` |
| Windows, ARM | `nbtui_windows_arm64.exe` |

On Linux or macOS, using your file's name:

```bash
chmod +x nbtui_linux_amd64
sudo mv nbtui_linux_amd64 /usr/local/bin/nbtui
nbtui          # terminal UI
nbtui --web    # browser UI
```

On Windows, in a terminal:

```powershell
.\nbtui_windows_amd64.exe
.\nbtui_windows_amd64.exe --web
```

If connecting fails with a permission error, see [Privileges](#privileges).

### Develop it

You need Go 1.24.2+ and `make`. Get the code:

```bash
git clone https://github.com/11kaze/Netbird-tui-web.git
cd Netbird-tui-web
```

Then, from the project folder:

| Command | Does |
|---|---|
| `make run` | run the terminal UI |
| `make web` | run the browser UI |
| `make test` | run the tests (works without NetBird) |
| `make build` | build for this machine: `bin/nbtui` |
| `make -j3 release VERSION=v0.1.0` | build for every system above, plus `checksums.txt`: `dist/` |

See [Contributing](#contributing) before sending changes.

## Features

- **Dashboard** — connection/management/signal/relay state, your NetBird IP &
  FQDN, interface type, versions, live peer counts, plus a **Management URLs**
  box: pick a previously-used server and connect, or add a new one. The history
  is remembered in `~/.config/nbtui/config.json` (the daemon's current URL is
  added automatically); no secrets are stored there.
- **Peers** — scrollable table: status, IP, P2P/relayed, latency, transfer,
  last handshake.
- **Profiles** — list NetBird profiles; **select** (switch account), **add**,
  **rename**, **remove**.
- **Networks** — list routed networks/resources; **select/deselect** (toggle).
- **Connect** — quick `up` with the active profile (`c`), or a dialog for a
  management URL + setup key, or SSO (`C`). **Disconnect** with confirmation.
- **Events** — recent daemon events (routing changes, warnings).
- **Log** — every command this tool runs, with its output, for transparency.
- Auto-refreshing status (every ~3s).

## Graphical UI

```bash
nbtui --web                          # opens the UI in your browser
nbtui --web --no-open                # only print the link
nbtui --web --listen 127.0.0.1:8080  # another port (default 7600)
```

The page is built into the same binary and needs no internet access. It covers
connect/disconnect, sign-in (setup key or SSO), peers with filtering, network
switches, profiles, and a log of commands and events. Keep the terminal open
while you use it; `Ctrl+C` stops it.

Because the page controls your VPN, it only listens on loopback addresses and
every request needs the random token in the printed link. The token changes each
time you start it. Don't share the link.

## Usage

```bash
nbtui                        # uses `netbird` from PATH
nbtui --netbird /usr/bin/netbird
nbtui --daemon-addr unix:///var/run/netbird.sock
nbtui --sudo                 # prefix privileged commands with sudo
```

### Keys

| Key | Action |
|---|---|
| `1`–`6`, `tab` / `shift+tab` | switch view |
| `c` | connect (`netbird up`, active profile) |
| `C` | connect with management URL + setup key, or SSO |
| `d` | disconnect (`netbird down`), with confirm |
| `r` | refresh status/profiles/networks |
| `^s` | toggle sudo mode |
| `q` / `ctrl+c` | quit |
| **Dashboard** | `↑↓` select management URL · `enter` connect with it · `a` add URL · `x` remove |
| **Profiles** | `enter` select · `a` add · `R` rename · `x` remove |
| **Networks** | `enter` / `s` toggle select |
| ↑/↓, PgUp/PgDn | scroll tables / panes |

## Privileges

`up`, `down`, `login`, `profile` and `networks` changes talk to the NetBird
daemon and usually need root on Linux. Either:

- run `nbtui` as root (e.g. `sudo nbtui`), or
- press `^s` (or start with `--sudo`) to prefix those commands with `sudo` —
  this needs passwordless sudo or a cached credential, since the TUI can't show
  a password prompt. With `--web`, tick **Make changes with sudo**; sudo asks for
  the password in the terminal running nbtui.

Read-only views (status, peer list, profile/network lists) typically work
without elevation.

## How it maps to the CLI

| TUI action | Command run |
|---|---|
| Dashboard / Peers / Events | `netbird status --json` |
| Profiles list | `netbird profile list` |
| Select / add / rename / remove profile | `netbird profile select\|add\|rename\|remove` |
| Networks list / toggle | `netbird networks list\|select --append\|deselect` |
| Connect (quick) | `netbird up` |
| Connect (key/SSO) | `netbird login [-m URL] [-k KEY] [--profile P]` then `netbird up` |
| Disconnect | `netbird down` |

Everything it runs is shown in the **Log** view.

## Contributing

Bug reports, fixes and features are welcome. For anything larger than a small
fix, [open an issue](https://github.com/11kaze/Netbird-tui-web/issues) first so the approach can be agreed before you write code.

### Reporting bugs

Include your OS, the output of `nbtui --version` and `netbird version`, the steps
to reproduce, and the relevant lines from the **Log** view. Remove setup keys,
the `--web` link token, and any IPs, hostnames or server URLs you don't want
public. Report security problems privately to the maintainers, not in an issue.

### Development setup

See [Develop it](#develop-it).

### Where things live

| Path | Contents |
|---|---|
| `main.go` | flags and startup |
| `internal/nb` | runs the `netbird` CLI and parses its output |
| `internal/ui` | terminal UI (Bubble Tea) |
| `internal/web` | local HTTP server; the page itself is in `static/` |
| `internal/store` | saved management URLs |

### Ground rules

- **Wrap the CLI, don't reimplement it.** Every `netbird` call goes through
  `nb.Runner`.
- **Never store or log secrets** such as setup keys.
- **Keep `--web` locked down.** It stays loopback-only, API routes that read
  state or run actions require the token, and user input is validated before it
  reaches the CLI. The page loads nothing from the internet.
- **Keep both UIs in mind.** If an action makes sense in both, add it to both or
  say in the pull request why not.
- **Stay pure Go and cross-platform.** Builds use `CGO_ENABLED=0`. Avoid new
  dependencies unless they are clearly needed.

### Submitting a pull request

1. Create a branch and keep it to one change.
2. Add or update tests, especially for CLI parsing and web endpoints.
3. Run `gofmt -l .` (it should print nothing), `make vet` and `make test`. Run
   `make tidy` if you changed dependencies, and `make release` if you touched
   platform-specific code.
4. Update this README if flags, keys or behaviour changed.
5. Describe what changed, why, and how you tested it. Add a screenshot for
   visible UI changes.

Don't commit `bin/` or `dist/`.

## License

[MIT](LICENSE)
