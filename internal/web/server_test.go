package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"netbird-tui-web/internal/nb"
	"netbird-tui-web/internal/store"
)

// setup starts a server around a fake CLI that logs its arguments.
func setup(t *testing.T) (*server, http.Handler, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	log := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "netbird")
	script := `#!/bin/sh
echo "$*" >> '` + log + `'
case "$1" in
login) echo "Please do the SSO login in your browser."; echo "https://sso.example/device?c=1"; exec sleep 30;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := newServer(nb.New(bin, "", false), store.Load(), "test")
	return s, s.handler(), log
}

func call(h http.Handler, method, path, token, host, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = host
	req.Header.Set(tokenHeader, token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

const local = "127.0.0.1:7600"

func waitJob(t *testing.T, s *server, ok func(job) bool) job {
	t.Helper()
	for i := 0; i < 250; i++ {
		s.mu.Lock()
		j := *s.jobs[len(s.jobs)-1]
		s.mu.Unlock()
		if ok(j) {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for job")
	return job{}
}

func TestAccessControl(t *testing.T) {
	s, h, _ := setup(t)
	if c := call(h, "GET", "/api/jobs", "", local, "").Code; c != 401 {
		t.Errorf("no token: %d, want 401", c)
	}
	if c := call(h, "GET", "/api/jobs", s.token, "evil.example:7600", "").Code; c != 403 {
		t.Errorf("foreign host: %d, want 403", c)
	}
	if c := call(h, "GET", "/api/jobs", s.token, local, "").Code; c != 200 {
		t.Errorf("valid: %d, want 200", c)
	}
	body := `{"code":"` + s.code + `"}`
	w := call(h, "POST", "/api/session", "", local, body)
	var got struct{ Token string }
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 200 || got.Token != s.token {
		t.Errorf("code exchange: %d %q", w.Code, w.Body)
	}
	if c := call(h, "POST", "/api/session", "", local, body).Code; c != 401 {
		t.Errorf("reused code: %d, want 401", c)
	}
	if c := call(h, "POST", "/api/session", "", local, `{"code":""}`).Code; c != 401 {
		t.Errorf("empty code: %d, want 401", c)
	}
}

func TestIsLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:1": true, "[::1]:1": true, "localhost:1": true,
		"0.0.0.0:1": false, ":1": false, "192.0.2.1:1": false, "127.0.0.1.evil.com:1": false,
	} {
		if isLoopback(addr) != want {
			t.Errorf("isLoopback(%q) = %v", addr, !want)
		}
	}
}

func TestRejectsBadInput(t *testing.T) {
	s, h, log := setup(t)
	for _, b := range []string{
		`{"action":"nope"}`, `{"action":"profile-add"}`, `{"action":"network","name":"--help"}`,
		`{"action":"profile-rename","name":"a","newName":"-b"}`, `{"action":"login","url":"--qr"}`,
	} {
		if c := call(h, "POST", "/api/action", s.token, local, b).Code; c != 400 {
			t.Errorf("%s: %d, want 400", b, c)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("CLI was called for rejected input")
	}
}

func TestNetworkSelectKeepsOthers(t *testing.T) {
	s, h, log := setup(t)
	call(h, "POST", "/api/action", s.token, local, `{"action":"network","name":"lab net","on":true}`)
	if j := waitJob(t, s, func(j job) bool { return !j.Running }); j.Error != "" {
		t.Fatal(j.Error)
	}
	b, _ := os.ReadFile(log)
	if got := strings.TrimSpace(string(b)); got != "networks select --append lab net" {
		t.Errorf("ran %q", got)
	}
}

func TestLoginShowsURLWhileRunningAndCancels(t *testing.T) {
	s, h, _ := setup(t)
	login := `{"action":"login","url":"https://nb.example:443"}`
	if c := call(h, "POST", "/api/action", s.token, local, login).Code; c != 202 {
		t.Fatalf("start: %d", c)
	}
	j := waitJob(t, s, func(j job) bool { return j.LoginURL != "" })
	if !j.Running || j.LoginURL != "https://sso.example/device?c=1" {
		t.Errorf("job = %+v", j)
	}
	if c := call(h, "POST", "/api/action", s.token, local, `{"action":"up"}`).Code; c != 409 {
		t.Errorf("second action: %d, want 409", c)
	}
	call(h, "POST", "/api/cancel", s.token, local, "")
	if j = waitJob(t, s, func(j job) bool { return !j.Running }); j.Error != "Cancelled" {
		t.Errorf("error = %q", j.Error)
	}
}
