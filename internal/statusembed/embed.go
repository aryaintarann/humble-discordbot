// Package statusembed builds the permanent status message.
package statusembed

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/config"
	"humblebot/internal/gameapi"
)

const (
	colourOnline  = 0x2ECC71
	colourOffline = 0xE74C3C
)

// Build returns the embed and its components. Links with an empty label or URL
// are skipped, because Discord rejects such link buttons.
func Build(s gameapi.Status, links []config.Link, now time.Time) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	status, colour := "🔴 Offline", colourOffline
	if s.Online {
		status, colour = "🟢 Online", colourOnline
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
	var btns []discordgo.MessageComponent
	for _, l := range links {
		if l.Label != "" && l.URL != "" {
			btns = append(btns, discordgo.Button{Label: l.Label, Style: discordgo.LinkButton, URL: l.URL})
		}
	}
	if len(btns) == 0 {
		return e, nil
	}
	return e, []discordgo.MessageComponent{discordgo.ActionsRow{Components: btns}}
}
