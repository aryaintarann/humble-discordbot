package config

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaultsPoll(t *testing.T) {
	p := write(t, `{"server_url":"http://1.2.3.4:50512","guild_id":"1","destinations":[{"label":"A","channel_id":"2"}]}`)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.PollSeconds != 45 {
		t.Fatalf("PollSeconds = %d, want 45", c.PollSeconds)
	}
}

func TestLoadRejectsEmptyDestinations(t *testing.T) {
	p := write(t, `{"server_url":"http://1.2.3.4:50512","guild_id":"1","destinations":[]}`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for empty destinations")
	}
}

func TestLoadRejectsMissingServerURL(t *testing.T) {
	p := write(t, `{"guild_id":"1","destinations":[{"label":"A","channel_id":"2"}]}`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for missing server_url")
	}
}

func TestLoadRejectsTooManyDestinations(t *testing.T) {
	dest := `{"label":"A","channel_id":"2"}`
	list := dest
	for i := 0; i < 25; i++ { // 26 total, Discord select menus hold at most 25
		list += "," + dest
	}
	p := write(t, `{"server_url":"http://1.2.3.4:50512","guild_id":"1","destinations":[`+list+`]}`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for more than 25 destinations")
	}
}
