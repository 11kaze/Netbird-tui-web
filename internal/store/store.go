// Package store persists small bits of TUI state that NetBird itself does not
// track for us — currently the list of management URLs the user has used, so the
// dashboard can offer "pick a previous one". No secrets are stored here.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const maxURLs = 10

type Config struct {
	ManagementURLs []string `json:"managementURLs"`
}

type Store struct {
	path string
	Cfg  Config
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "nbtui", "config.json")
}

// Load reads the config file; a missing or unreadable file yields an empty
// config rather than an error (the TUI should always start).
func Load() *Store {
	s := &Store{path: configPath()}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.Cfg)
	}
	return s
}

func (s *Store) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.Cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// AddURL prepends a new management URL (most-recent first). It is a no-op if the
// URL is already known; it returns whether the list changed.
func (s *Store) AddURL(u string) bool {
	u = strings.TrimSpace(u)
	if u == "" {
		return false
	}
	for _, e := range s.Cfg.ManagementURLs {
		if e == u {
			return false
		}
	}
	s.Cfg.ManagementURLs = append([]string{u}, s.Cfg.ManagementURLs...)
	if len(s.Cfg.ManagementURLs) > maxURLs {
		s.Cfg.ManagementURLs = s.Cfg.ManagementURLs[:maxURLs]
	}
	return true
}

func (s *Store) RemoveURL(u string) {
	var out []string
	for _, e := range s.Cfg.ManagementURLs {
		if e != u {
			out = append(out, e)
		}
	}
	s.Cfg.ManagementURLs = out
}
