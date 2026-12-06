package presence

import (
	"testing"

	"humblebot/internal/gameapi"
)

func TestLineOnline(t *testing.T) {
	got := Line(gameapi.Status{Online: true, Players: 87, MaxPlayers: 128})
	if got != "🟢 Online • 87/128 players" {
		t.Fatalf("got %q", got)
	}
}

func TestLineOffline(t *testing.T) {
	if got := Line(gameapi.Status{}); got != "🔴 Offline" {
		t.Fatalf("got %q", got)
	}
}
