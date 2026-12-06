// Package presence builds the text shown on the bot's profile.
package presence

import (
	"fmt"

	"humblebot/internal/gameapi"
)

func Line(s gameapi.Status) string {
	if !s.Online {
		return "Server offline"
	}
	return fmt.Sprintf("[%d/%d] on Humble Roleplay", s.Players, s.MaxPlayers)
}
