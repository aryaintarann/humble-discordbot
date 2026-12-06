// Package statusembed builds the permanent status message.
package statusembed

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/gameapi"
)

const (
	colourOnline  = 0x2ECC71
	colourOffline = 0xE74C3C
)

// Build returns the embed and its components. With no connectURL there is no
// button, because Discord rejects a link button with an empty URL.
func Build(s gameapi.Status, connectURL string, now time.Time) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	status, colour := "Offline", colourOffline
	if s.Online {
		status, colour = "Online", colourOnline
	}
	e := &discordgo.MessageEmbed{
		Title: "Humble Roleplay",
		Color: colour,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "STATUS", Value: status, Inline: true},
			{Name: "PLAYERS", Value: fmt.Sprintf("%d/%d", s.Players, s.MaxPlayers), Inline: true},
		},
		Footer:    &discordgo.MessageEmbedFooter{Text: "Diperbarui"},
		Timestamp: now.UTC().Format(time.RFC3339),
	}
	if connectURL == "" {
		return e, nil
	}
	return e, []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: "Connect", Style: discordgo.LinkButton, URL: connectURL},
	}}}
}
