// Package presence builds the text shown on the bot's profile.
package presence

import (
	"fmt"

	"humblebot/internal/gameapi"
)

func Line(s gameapi.Status) string {
	if !s.Online {
		return "🔴 Offline"
	}
	return fmt.Sprintf("🟢 Online • %d/%d players", s.Players, s.MaxPlayers)
}
