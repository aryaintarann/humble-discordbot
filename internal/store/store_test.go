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

func TestTemplatesSaveReplaceDeleteAndKeepStatus(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s, _ := Load(p)
	if err := s.SetStatusMessage("c", "m"); err != nil {
		t.Fatal(err)
	}
	_ = s.SaveTemplate(Template{Name: "a", Title: "1"})
	_ = s.SaveTemplate(Template{Name: "a", Title: "2"})
	_ = s.SetStatusMessage("c2", "m2") // must not wipe templates
	s2, _ := Load(p)
	if ts := s2.Templates(); len(ts) != 1 || ts[0].Title != "2" {
		t.Fatalf("got %+v", ts)
	}
	if ok, _ := s2.DeleteTemplate("a"); !ok || len(s2.Templates()) != 0 {
		t.Fatal("delete failed")
	}
	if ok, _ := s2.DeleteTemplate("zzz"); ok {
		t.Fatal("deleting unknown name must report false")
	}
}

func TestTemplatesLimit(t *testing.T) {
	s, _ := Load(filepath.Join(t.TempDir(), "state.json"))
	for i := 0; i < MaxTemplates; i++ {
		if err := s.SaveTemplate(Template{Name: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveTemplate(Template{Name: "extra"}); err != ErrTooMany {
		t.Fatalf("got %v", err)
	}
}

func TestNotifyPersists(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetNotify(true, "hidup"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNotify(false, "mati"); err != nil {
		t.Fatal(err)
	}
	s, err = Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if up, down := s.Notify(); up != "hidup" || down != "mati" {
		t.Fatalf("got %q %q", up, down)
	}
}

func TestStickiesPersistPerChannel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s, _ := Load(p)
	for _, ch := range []string{"a", "b"} {
		if err := s.SetSticky(ch, Sticky{Title: ch, MessageID: "1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteSticky("a"); err != nil {
		t.Fatal(err)
	}
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Sticky("a"); ok {
		t.Fatal("a must be gone")
	}
	if got, ok := s.Sticky("b"); !ok || got.Title != "b" || got.MessageID != "1" {
		t.Fatalf("got %+v", got)
	}
}
