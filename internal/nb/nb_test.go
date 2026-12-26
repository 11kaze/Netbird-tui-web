package nb

import (
	"encoding/json"
	"testing"
)

func TestParseProfiles(t *testing.T) {
	out := "NAME         ACTIVE\ndefault      *\nwork  \n"
	ps := parseProfiles(out)
	if len(ps) != 2 {
		t.Fatalf("want 2 profiles, got %d: %+v", len(ps), ps)
	}
	if ps[0].Name != "default" || !ps[0].Active {
		t.Errorf("profile 0 = %+v, want default/active", ps[0])
	}
	if ps[1].Name != "work" || ps[1].Active {
		t.Errorf("profile 1 = %+v, want work/inactive", ps[1])
	}
}

func TestParseNetworks(t *testing.T) {
	out := `Available Networks:

  - ID: office network
    Network: 192.0.2.0/24
    Status: Selected

  - ID: example-dev
    Network: 198.51.100.0/24
    Status: Not Selected
`
	ns := parseNetworks(out)
	if len(ns) != 2 {
		t.Fatalf("want 2 networks, got %d: %+v", len(ns), ns)
	}
	if ns[0].ID != "office network" || ns[0].Network != "192.0.2.0/24" || !ns[0].Selected() {
		t.Errorf("net 0 = %+v", ns[0])
	}
	if ns[1].ID != "example-dev" || ns[1].Selected() {
		t.Errorf("net 1 = %+v, want not selected", ns[1])
	}
}

func TestStatusUnmarshal(t *testing.T) {
	// Trimmed sample matching `netbird status --json` (0.85.x).
	raw := `{"peers":{"total":2,"connected":1,"details":[
	 {"fqdn":"host-a.netbird.selfhosted","netbirdIp":"100.64.0.2","status":"Connected","connectionType":"P2P","lastWireguardHandshake":"2026-12-25T00:10:16Z","transferReceived":2048,"transferSent":1024,"latency":1500000},
	 {"fqdn":"host-b.netbird.selfhosted","netbirdIp":"100.64.0.3","status":"Idle","connectionType":"-","lastWireguardHandshake":"0001-01-01T00:00:00Z","latency":0}]},
	 "cliVersion":"0.85.1","daemonVersion":"0.85.1","daemonStatus":"Connected",
	 "management":{"url":"https://api.example:443","connected":true},
	 "signal":{"url":"https://api.example:443","connected":true},
	 "relays":{"total":2,"available":1},
	 "netbirdIp":"100.64.0.1/16","fqdn":"me.netbird.selfhosted","wireguardPort":51820,
	 "usesKernelInterface":true,"profileName":"default",
	 "events":[{"id":"x","severity":"WARNING","category":"NETWORK","message":"Routing peer changed","timestamp":"2026-12-25T11:47:39Z","metadata":{"network":"203.0.113.0/24","id":"lab network"}}]}`

	var s Status
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !s.Connected() {
		t.Error("want Connected()=true")
	}
	if s.Peers.Total != 2 || s.Peers.Connected != 1 || len(s.Peers.Details) != 2 {
		t.Errorf("peers summary wrong: %+v", s.Peers)
	}
	if got := s.Peers.Details[0].Host(); got != "host-a" {
		t.Errorf("Host() = %q, want host-a", got)
	}
	if s.Peers.Details[0].Latency != 1500000 {
		t.Errorf("latency = %d", s.Peers.Details[0].Latency)
	}
	if len(s.Events) != 1 || s.Events[0].Metadata["network"] != "203.0.113.0/24" {
		t.Errorf("events wrong: %+v", s.Events)
	}
	if s.Relays.Available != 1 || s.Relays.Total != 2 {
		t.Errorf("relays wrong: %+v", s.Relays)
	}
}
