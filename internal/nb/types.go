package nb

import (
	"strings"
	"time"
)

// Status is the subset of `netbird status --json` we render.
type Status struct {
	Peers struct {
		Total     int    `json:"total"`
		Connected int    `json:"connected"`
		Details   []Peer `json:"details"`
	} `json:"peers"`

	CLIVersion            string      `json:"cliVersion"`
	DaemonVersion         string      `json:"daemonVersion"`
	DaemonStatus          string      `json:"daemonStatus"`
	Management            ConnState   `json:"management"`
	Signal                ConnState   `json:"signal"`
	Relays                RelayState  `json:"relays"`
	NetbirdIP             string      `json:"netbirdIp"`
	NetbirdIPv6           string      `json:"netbirdIpv6"`
	PublicKey             string      `json:"publicKey"`
	FQDN                  string      `json:"fqdn"`
	WireguardPort         int         `json:"wireguardPort"`
	UsesKernelInterface   bool        `json:"usesKernelInterface"`
	ProfileName           string      `json:"profileName"`
	LazyConnectionEnabled bool        `json:"lazyConnectionEnabled"`
	QuantumResistance     bool        `json:"quantumResistance"`
	DNSServers            []DNSServer `json:"dnsServers"`
	Events                []Event     `json:"events"`
}

// Connected reports whether the overlay is actually up (management reachable).
func (s *Status) Connected() bool {
	return s != nil && s.Management.Connected
}

type ConnState struct {
	URL       string `json:"url"`
	Connected bool   `json:"connected"`
	Error     string `json:"error"`
}

type RelayState struct {
	Total     int     `json:"total"`
	Available int     `json:"available"`
	Details   []Relay `json:"details"`
}

type Relay struct {
	URI       string `json:"uri"`
	Available bool   `json:"available"`
	Error     string `json:"error"`
}

type Peer struct {
	FQDN             string    `json:"fqdn"`
	NetbirdIP        string    `json:"netbirdIp"`
	NetbirdIPv6      string    `json:"netbirdIpv6"`
	PublicKey        string    `json:"publicKey"`
	Status           string    `json:"status"`
	ConnectionType   string    `json:"connectionType"`
	Relayed          bool      `json:"relayed"`
	LastHandshake    time.Time `json:"lastWireguardHandshake"`
	LastStatusUpdate time.Time `json:"lastStatusUpdate"`
	TransferRx       int64     `json:"transferReceived"`
	TransferTx       int64     `json:"transferSent"`
	Latency          int64     `json:"latency"` // nanoseconds
}

// Host is the short peer name (first label of the FQDN).
func (p Peer) Host() string {
	if i := strings.IndexByte(p.FQDN, '.'); i > 0 {
		return p.FQDN[:i]
	}
	return p.FQDN
}

type DNSServer struct {
	Servers []string `json:"servers"`
	Domains []string `json:"domains"`
	Enabled bool     `json:"enabled"`
	Error   string   `json:"error"`
}

type Event struct {
	ID          string            `json:"id"`
	Severity    string            `json:"severity"`
	Category    string            `json:"category"`
	Message     string            `json:"message"`
	UserMessage string            `json:"userMessage"`
	Timestamp   time.Time         `json:"timestamp"`
	Metadata    map[string]string `json:"metadata"`
}

// Profile is one native NetBird client profile.
type Profile struct {
	Name   string
	Active bool
}

// Network is a routed NetBird network/resource.
type Network struct {
	ID      string
	Network string
	Status  string
}

func (n Network) Selected() bool { return strings.EqualFold(n.Status, "Selected") }

// parseProfiles reads the tabular output of `netbird profile list`.
//
//	NAME         ACTIVE
//	default      *
//	work
func parseProfiles(out string) []Profile {
	var ps []Profile
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		up := strings.ToUpper(t)
		if strings.HasPrefix(up, "NAME") && strings.Contains(up, "ACTIVE") {
			continue
		}
		active := strings.HasSuffix(t, "*")
		name := strings.TrimSpace(strings.TrimSuffix(t, "*"))
		if name == "" {
			continue
		}
		ps = append(ps, Profile{Name: name, Active: active})
	}
	return ps
}

// parseNetworks reads the block output of `netbird networks list`.
//
//   - ID: office network
//     Network: 192.0.2.0/24
//     Status: Selected
func parseNetworks(out string) []Network {
	var ns []Network
	var cur *Network
	flush := func() {
		if cur != nil && cur.ID != "" {
			ns = append(ns, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "- ID:"):
			flush()
			cur = &Network{ID: strings.TrimSpace(strings.TrimPrefix(t, "- ID:"))}
		case cur != nil && strings.HasPrefix(t, "Network:"):
			cur.Network = strings.TrimSpace(strings.TrimPrefix(t, "Network:"))
		case cur != nil && strings.HasPrefix(t, "Status:"):
			cur.Status = strings.TrimSpace(strings.TrimPrefix(t, "Status:"))
		}
	}
	flush()
	return ns
}
