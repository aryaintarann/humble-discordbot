package statusembed

import (
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/config"
	"humblebot/internal/gameapi"
)

var one = []config.Link{{Label: "Connect", URL: "https://cfx.re/join/x"}}

var now = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func field(e *discordgo.MessageEmbed, name string) string {
	for _, f := range e.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

func TestBuildOnlineColourAndFields(t *testing.T) {
	e, _ := Build(gameapi.Status{Online: true, Players: 87, MaxPlayers: 128}, one, now)
	if e.Color != 0x2ECC71 {
		t.Fatalf("colour %x", e.Color)
	}
	if got := field(e, "PLAYERS"); got != "87/128" {
		t.Fatalf("players %q", got)
	}
	if got := field(e, "STATUS"); got != "🟢 Online" {
		t.Fatalf("status %q", got)
	}
}

func TestBuildOfflineColour(t *testing.T) {
	e, _ := Build(gameapi.Status{}, one, now)
	if e.Color != 0xE74C3C {
		t.Fatalf("colour %x", e.Color)
	}
	if got := field(e, "STATUS"); got != "🔴 Offline" {
		t.Fatalf("status %q", got)
	}
}

func TestBuildHasConnectButton(t *testing.T) {
	_, comps := Build(gameapi.Status{Online: true}, one, now)
	row := comps[0].(discordgo.ActionsRow)
	b := row.Components[0].(discordgo.Button)
	if b.Label != "Connect" || b.URL != "https://cfx.re/join/x" || b.Style != discordgo.LinkButton {
		t.Fatalf("button %+v", b)
	}
}

func TestBuildNoButtonWithoutURL(t *testing.T) {
	_, comps := Build(gameapi.Status{Online: true}, nil, now)
	if len(comps) != 0 {
		t.Fatalf("want no components, got %d", len(comps))
	}
}

func TestBuildTwoButtons(t *testing.T) {
	links := []config.Link{{Label: "Server 1", URL: "https://a"}, {Label: "Server 2", URL: "https://b"}}
	_, comps := Build(gameapi.Status{Online: true}, links, now)
	row := comps[0].(discordgo.ActionsRow)
	if len(row.Components) != 2 || row.Components[1].(discordgo.Button).Label != "Server 2" {
		t.Fatalf("row %+v", row.Components)
	}
}
