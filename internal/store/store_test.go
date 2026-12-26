package store

import (
	"fmt"
	"testing"
)

func TestAddURL(t *testing.T) {
	s := &Store{}

	if !s.AddURL("https://a:443") {
		t.Fatal("first add should report changed")
	}
	if s.AddURL("https://a:443") {
		t.Fatal("duplicate add should be a no-op")
	}
	if s.AddURL("  ") {
		t.Fatal("blank add should be a no-op")
	}

	// Most-recent-first ordering.
	s.AddURL("https://b:443")
	if s.Cfg.ManagementURLs[0] != "https://b:443" {
		t.Errorf("newest should be first, got %v", s.Cfg.ManagementURLs)
	}

	// Cap at maxURLs.
	for i := 0; i < 20; i++ {
		s.AddURL(fmt.Sprintf("https://host%d:443", i))
	}
	if len(s.Cfg.ManagementURLs) != maxURLs {
		t.Errorf("want capped at %d, got %d", maxURLs, len(s.Cfg.ManagementURLs))
	}
}

func TestRemoveURL(t *testing.T) {
	s := &Store{Cfg: Config{ManagementURLs: []string{"a", "b", "c"}}}
	s.RemoveURL("b")
	if len(s.Cfg.ManagementURLs) != 2 || s.Cfg.ManagementURLs[0] != "a" || s.Cfg.ManagementURLs[1] != "c" {
		t.Errorf("remove failed: %v", s.Cfg.ManagementURLs)
	}
	s.RemoveURL("missing") // no-op
	if len(s.Cfg.ManagementURLs) != 2 {
		t.Errorf("removing missing should be a no-op: %v", s.Cfg.ManagementURLs)
	}
}
