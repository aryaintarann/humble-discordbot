package presence

import (
	"testing"

	"humblebot/internal/gameapi"
)

func TestLineOnline(t *testing.T) {
	got := Line(gameapi.Status{Online: true, Players: 87, MaxPlayers: 128})
	if got != "[87/128] on Humble Roleplay" {
		t.Fatalf("got %q", got)
	}
}

func TestLineOffline(t *testing.T) {
	if got := Line(gameapi.Status{}); got != "Server offline" {
		t.Fatalf("got %q", got)
	}
}
