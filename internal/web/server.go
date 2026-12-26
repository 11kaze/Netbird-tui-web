// Package web serves the graphical UI: a small loopback-only HTTP server that
// exposes the same nb.Runner operations as the terminal UI to a browser page.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"netbird-tui-web/internal/nb"
	"netbird-tui-web/internal/store"
)

//go:embed static
var staticFS embed.FS

const (
	tokenHeader   = "X-Nbtui-Token"
	actionTimeout = 5 * time.Minute // SSO logins wait for a human
	maxHistory    = 100
	maxOutput     = 64 << 10
)

// job is one netbird command (or login+up sequence) started from the page.
type job struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	Running  bool      `json:"running"`
	Output   string    `json:"output"`
	Error    string    `json:"error"`
	LoginURL string    `json:"loginUrl"`
	Started  time.Time `json:"started"`
}

type server struct {
	token   string
	version string

	mu     sync.Mutex
	runner nb.Runner
	store  *store.Store
	code   string // one-time code handed to the auto-opened browser
	jobs   []*job // oldest first; at most the last one is running
	nextID int
	cancel context.CancelFunc
}

func newServer(r *nb.Runner, st *store.Store, version string) *server {
	return &server{token: randomHex(), code: randomHex(), version: version, runner: *r, store: st}
}

func randomHex() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Run serves the UI until the process is interrupted.
func Run(r *nb.Runner, listen, version string, open bool) error {
	if !isLoopback(listen) {
		return fmt.Errorf("--listen %s: only loopback addresses are allowed, because this page controls your VPN", listen)
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("%w (is nbtui --web already running? try --listen 127.0.0.1:0)", err)
	}
	s := newServer(r, store.Load(), version)
	base := "http://" + ln.Addr().String() + "/"

	fmt.Printf("NetBird UI: %s#token=%s\n", base, s.token)
	fmt.Println("This link gives control of NetBird; keep it private. Press Ctrl+C to stop.")
	if open {
		// Command lines are visible to other local users, so the browser is
		// started with a code that works only once rather than the token.
		if err := openBrowser(base + "#code=" + s.code); err != nil {
			fmt.Println("Could not open a browser; use the link above.")
		}
	}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	return srv.Serve(ln)
}

func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func openBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (s *server) handler() http.Handler {
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("POST /api/session", s.handleSession)
	mux.HandleFunc("GET /api/state", s.auth(s.handleState))
	mux.HandleFunc("GET /api/jobs", s.auth(s.handleJobs))
	mux.HandleFunc("POST /api/cancel", s.auth(s.handleCancel))
	mux.HandleFunc("POST /api/action", s.auth(s.handleAction))

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Reject foreign Host headers so DNS rebinding cannot reach us.
		if !isLoopback(req.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, req)
	})
}

func same(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if !same(req.Header.Get(tokenHeader), s.token) {
			writeError(w, http.StatusUnauthorized, "This page is not signed in. Open the link printed by nbtui --web.")
			return
		}
		next(w, req)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, req *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 16<<10)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return false
	}
	return true
}

// handleSession trades the one-time code for the session token.
func (s *server) handleSession(w http.ResponseWriter, req *http.Request) {
	var in struct{ Code string }
	if !readJSON(w, req, &in) {
		return
	}
	s.mu.Lock()
	ok := s.code != "" && same(in.Code, s.code)
	if ok {
		s.code = ""
	}
	s.mu.Unlock()
	if !ok {
		writeError(w, http.StatusUnauthorized, "This link was already used. Open the one printed by nbtui --web.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": s.token})
}

type network struct {
	ID       string `json:"id"`
	Network  string `json:"network"`
	Selected bool   `json:"selected"`
}

type profile struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type state struct {
	Version       string     `json:"version"`
	Status        *nb.Status `json:"status"`
	StatusError   string     `json:"statusError"`
	Profiles      []profile  `json:"profiles"`
	ProfilesError string     `json:"profilesError"`
	Networks      []network  `json:"networks"`
	NetworksError string     `json:"networksError"`
	URLs          []string   `json:"urls"`
	Sudo          bool       `json:"sudo"`
	Root          bool       `json:"root"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *server) handleState(w http.ResponseWriter, req *http.Request) {
	s.mu.Lock()
	r := s.runner
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(req.Context(), nb.DefaultTimeout)
	defer cancel()

	out := state{Version: s.version, Profiles: []profile{}, Networks: []network{}, Root: os.Geteuid() == 0}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		st, err := r.Status(ctx)
		out.Status, out.StatusError = st, errText(err)
	}()
	go func() {
		defer wg.Done()
		ps, err := r.Profiles(ctx)
		for _, p := range ps {
			out.Profiles = append(out.Profiles, profile{p.Name, p.Active})
		}
		out.ProfilesError = errText(err)
	}()
	go func() {
		defer wg.Done()
		ns, err := r.Networks(ctx)
		for _, n := range ns {
			out.Networks = append(out.Networks, network{n.ID, n.Network, n.Selected()})
		}
		out.NetworksError = errText(err)
	}()
	wg.Wait()

	s.mu.Lock()
	if out.Status != nil && s.store.AddURL(out.Status.Management.URL) {
		_ = s.store.Save()
	}
	out.URLs = append([]string{}, s.store.Cfg.ManagementURLs...)
	out.Sudo = s.runner.Sudo
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleJobs(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	out := make([]job, len(s.jobs))
	for i, j := range s.jobs {
		out[i] = *j
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleCancel(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, struct{}{})
}

type actionReq struct {
	Action   string `json:"action"`
	Name     string `json:"name"`
	NewName  string `json:"newName"`
	URL      string `json:"url"`
	SetupKey string `json:"setupKey"`
	Profile  string `json:"profile"`
	On       bool   `json:"on"`
}

// checkArg rejects values the CLI would read as a flag instead of a name.
func checkArg(what, v string) error {
	if v == "" {
		return fmt.Errorf("%s is required", what)
	}
	if strings.HasPrefix(v, "-") {
		return fmt.Errorf("%s cannot start with a dash", what)
	}
	return nil
}

func checkURL(v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("server must be a full address such as https://netbird.example.com:443")
	}
	return nil
}

type runFunc func(context.Context, *nb.Runner) (string, error)

// plan validates a request and returns the command to run for it.
func plan(in actionReq) (title string, run runFunc, err error) {
	switch in.Action {
	case "up":
		return "Connect", func(c context.Context, r *nb.Runner) (string, error) { return r.Up(c) }, nil
	case "down":
		return "Disconnect", func(c context.Context, r *nb.Runner) (string, error) { return r.Down(c) }, nil
	case "login":
		if err := checkURL(in.URL); err != nil {
			return "", nil, err
		}
		if in.Profile != "" {
			if err := checkArg("profile", in.Profile); err != nil {
				return "", nil, err
			}
		}
		return "Sign in to " + in.URL, func(c context.Context, r *nb.Runner) (string, error) {
			if out, err := r.Login(c, in.URL, in.SetupKey, in.Profile); err != nil {
				return out, err
			}
			return r.Up(c)
		}, nil
	case "profile-select", "profile-add", "profile-remove", "profile-rename":
		if err := checkArg("profile name", in.Name); err != nil {
			return "", nil, err
		}
		switch in.Action {
		case "profile-select":
			return "Switch to profile " + in.Name, func(c context.Context, r *nb.Runner) (string, error) { return r.ProfileSelect(c, in.Name) }, nil
		case "profile-add":
			return "Add profile " + in.Name, func(c context.Context, r *nb.Runner) (string, error) { return r.ProfileAdd(c, in.Name) }, nil
		case "profile-remove":
			return "Remove profile " + in.Name, func(c context.Context, r *nb.Runner) (string, error) { return r.ProfileRemove(c, in.Name) }, nil
		}
		if err := checkArg("new name", in.NewName); err != nil {
			return "", nil, err
		}
		return "Rename profile " + in.Name + " to " + in.NewName, func(c context.Context, r *nb.Runner) (string, error) {
			return r.ProfileRename(c, in.Name, in.NewName)
		}, nil
	case "network":
		if err := checkArg("network", in.Name); err != nil {
			return "", nil, err
		}
		if in.On {
			return "Turn on network " + in.Name, func(c context.Context, r *nb.Runner) (string, error) { return r.NetworkSelect(c, in.Name) }, nil
		}
		return "Turn off network " + in.Name, func(c context.Context, r *nb.Runner) (string, error) { return r.NetworkDeselect(c, in.Name) }, nil
	}
	return "", nil, errors.New("unknown action")
}

func (s *server) handleAction(w http.ResponseWriter, req *http.Request) {
	var in actionReq
	if !readJSON(w, req, &in) {
		return
	}
	for _, p := range []*string{&in.Name, &in.NewName, &in.URL, &in.SetupKey, &in.Profile} {
		*p = strings.TrimSpace(*p)
	}

	// Settings of this tool, not netbird commands.
	switch in.Action {
	case "sudo":
		s.mu.Lock()
		s.runner.Sudo = in.On
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, struct{}{})
		return
	case "url-remove":
		s.mu.Lock()
		s.store.RemoveURL(in.URL)
		err := s.store.Save()
		s.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, struct{}{})
		return
	}

	title, run, err := plan(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		writeError(w, http.StatusConflict, "Another command is still running.")
		return
	}
	if in.Action == "login" && s.store.AddURL(in.URL) {
		_ = s.store.Save()
	}
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	s.cancel = cancel
	s.nextID++
	j := &job{ID: s.nextID, Title: title, Running: true, Started: time.Now()}
	s.jobs = append(s.jobs, j)
	if len(s.jobs) > maxHistory {
		s.jobs = s.jobs[len(s.jobs)-maxHistory:]
	}
	r := s.runner
	r.Tee = &jobWriter{s, j}
	go func() {
		defer cancel()
		_, err := run(ctx, &r)
		s.mu.Lock()
		defer s.mu.Unlock()
		j.Running, j.LoginURL, s.cancel = false, "", nil
		switch {
		case err == nil:
		case errors.Is(ctx.Err(), context.Canceled):
			j.Error = "Cancelled"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			j.Error = "Timed out after " + actionTimeout.String()
		default:
			j.Error = err.Error()
		}
	}()
	writeJSON(w, http.StatusAccepted, *j)
}

var loginURLRe = regexp.MustCompile(`(?is)(?:browser|log ?in).*?(https?://\S+)\s`)

// jobWriter appends live command output to a job.
type jobWriter struct {
	s *server
	j *job
}

func (w *jobWriter) Write(p []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	w.j.Output += string(p)
	if n := len(w.j.Output); n > maxOutput {
		w.j.Output = strings.ToValidUTF8(w.j.Output[n-maxOutput:], "")
	}
	if m := loginURLRe.FindStringSubmatch(w.j.Output); m != nil {
		w.j.LoginURL = m[1]
	}
	return len(p), nil
}
