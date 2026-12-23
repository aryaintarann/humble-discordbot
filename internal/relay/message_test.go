package relay

import (
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

var roles = []*discordgo.Role{
	{ID: "0", Name: "@everyone"},
	{ID: "1", Name: "Admin"},
	{ID: "2", Name: "Admin Senior"},
	{ID: "3", Name: "Warga"},
}

func TestTagRoles(t *testing.T) {
	for in, want := range map[string]string{
		"@Warga restart":       "<@&3> restart",
		"halo @warga, @ADMIN!": "halo <@&3>, <@&1>!",
		"@Admin Senior @Admin": "<@&2> <@&1>",
		"@Wargaku":             "@Wargaku",
		"mail admin@warga.id":  "mail admin@warga.id",
		"@everyone @here":      "@everyone @here",
		"<@&3> @Lain é@":       "<@&3> @Lain é@",
	} {
		if got := tagRoles(in, roles); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestBuildMessage(t *testing.T) {
	m, err := BuildMessage(" Judul ", "Isi @Warga", "https://x.test/@Warga/a.png", roles)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# Judul\nIsi <@&3>"; m.Content != want || len(m.Embeds) != 1 || m.Embeds[0].Image.URL != "https://x.test/@Warga/a.png" {
		t.Fatalf("got %q embeds=%d", m.Content, len(m.Embeds))
	}
	if p := m.AllowedMentions.Parse; len(p) != 2 || p[0] != "roles" || p[1] != "everyone" {
		t.Fatalf("mentions must ping roles and everyone, got %v", p)
	}
}

func TestBuildMessageRejects(t *testing.T) {
	for name, c := range map[string][3]string{
		"empty title": {"  ", "I", ""},
		"empty body":  {"J", " ", ""},
		"http image":  {"J", "I", "http://x.test/a.png"},
		"too long":    {"J", strings.Repeat("a", 1997), ""},
	} {
		if _, err := BuildMessage(c[0], c[1], c[2], nil); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
	if _, err := BuildMessage("J", strings.Repeat("é", 1996), "", nil); err != nil {
		t.Errorf("exactly 2000 characters should pass: %v", err)
	}
}
