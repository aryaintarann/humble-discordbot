package store

import (
	"path/filepath"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatusMessage("chan1", "msg1"); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	c, m := s2.StatusMessage()
	if c != "chan1" || m != "msg1" {
		t.Fatalf("got %q %q", c, m)
	}
}

func TestStoreMissingFileIsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c, m := s.StatusMessage(); c != "" || m != "" {
		t.Fatalf("want empty, got %q %q", c, m)
	}
}
