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

func TestTagChannels(t *testing.T) {
	channels := []*discordgo.Channel{
		{ID: "1", Name: "info"},
		{ID: "2", Name: "info-server"},
		{ID: "3", Name: "📢・rules"},
		{ID: "4", Name: "Voice Umum", Type: discordgo.ChannelTypeGuildVoice},
		{ID: "5", Name: "kategori", Type: discordgo.ChannelTypeGuildCategory},
	}
	for in, want := range map[string]string{
		"baca #info.":               "baca <#1>.",
		"#info-server #INFO":        "<#2> <#1>",
		"#info-lama #infoku":        "#info-lama #infoku",
		"#📢・rules #voice umum":      "<#3> <#4>",
		"#kategori <#1> # info":     "#kategori <#1> # info",
		"https://x.id/#info a#info": "https://x.id/#info a#info",
	} {
		if got := tagChannels(in, channels); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestBuildMessage(t *testing.T) {
	m, err := BuildMessage(" Judul ", "Isi @Warga #info", "https://x.test/a.png", roles, []*discordgo.Channel{{ID: "9", Name: "info"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "# Judul\nIsi <@&3> <#9>"; m.Content != want {
		t.Fatalf("got %q", m.Content)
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
		if _, err := BuildMessage(c[0], c[1], c[2], nil, nil); err == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
	if _, err := BuildMessage("J", strings.Repeat("é", 1996), "", nil, nil); err != nil {
		t.Errorf("exactly 2000 characters should pass: %v", err)
	}
}
