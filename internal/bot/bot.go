// Package bot wires discordgo to the status poller and the admin relay panel.
package bot

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/auth"
	"humblebot/internal/config"
	"humblebot/internal/gameapi"
	"humblebot/internal/presence"
	"humblebot/internal/relay"
	"humblebot/internal/statusembed"
	"humblebot/internal/store"
)

const (
	btnOpen     = "relay_open"
	selDest     = "relay_dest"
	modalPrefix = "relay_modal:"
	embedEvery  = 60 * time.Second
)

func destinationFromCustomID(id string) (string, bool) {
	ch, ok := strings.CutPrefix(id, modalPrefix)
	if !ok || ch == "" {
		return "", false
	}
	return ch, true
}

type bot struct {
	s   *discordgo.Session
	cfg config.Config
	st  *store.Store
	hc  *http.Client
}

func Run(ctx context.Context, token string, cfg config.Config, st *store.Store) error {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return err
	}
	// Only guild + interaction events are needed, so skip every cache to save RAM.
	s.Identify.Intents = discordgo.IntentsGuilds
	s.StateEnabled = false
	b := &bot{s: s, cfg: cfg, st: st, hc: &http.Client{Timeout: 5 * time.Second}}
	s.AddHandler(b.onReady)
	s.AddHandler(b.onInteraction)
	if err := s.Open(); err != nil {
		return err
	}
	defer s.Close()

	presenceTick := time.NewTicker(time.Duration(cfg.PollSeconds) * time.Second)
	embedTick := time.NewTicker(embedEvery)
	defer presenceTick.Stop()
	defer embedTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-presenceTick.C:
			b.updatePresence(ctx)
		case <-embedTick.C:
			b.updateStatusMessage(ctx)
		}
	}
}

func (b *bot) fetch(ctx context.Context) gameapi.Status {
	return gameapi.Fetch(ctx, b.hc, b.cfg.ServerURL)
}

// Sent every tick, not only on change: a gateway reconnect drops the presence.
func (b *bot) updatePresence(ctx context.Context) {
	if err := b.s.UpdateCustomStatus(presence.Line(b.fetch(ctx))); err != nil {
		log.Printf("presence: %v", err)
	}
}

func isNotFound(err error) bool {
	var re *discordgo.RESTError
	return errors.As(err, &re) && re.Response != nil && re.Response.StatusCode == http.StatusNotFound
}

func (b *bot) updateStatusMessage(ctx context.Context) {
	ch, msg := b.st.StatusMessage()
	if ch == "" || msg == "" {
		return
	}
	e, comps := statusembed.Build(b.fetch(ctx), b.cfg.ConnectURL, time.Now())
	if comps == nil {
		comps = []discordgo.MessageComponent{}
	}
	_, err := b.s.ChannelMessageEditComplex(&discordgo.MessageEdit{
		ID: msg, Channel: ch, Embeds: &[]*discordgo.MessageEmbed{e}, Components: &comps,
	})
	if isNotFound(err) { // someone deleted it: post a new one
		if _, err = b.postStatus(ch, e, comps); err != nil {
			log.Printf("status recreate: %v", err)
		}
		return
	}
	if err != nil {
		log.Printf("status edit: %v", err)
	}
}

func (b *bot) postStatus(channelID string, e *discordgo.MessageEmbed, comps []discordgo.MessageComponent) (*discordgo.Message, error) {
	m, err := b.s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}, Components: comps})
	if err != nil {
		return nil, err
	}
	return m, b.st.SetStatusMessage(channelID, m.ID)
}

func (b *bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	cmds := []*discordgo.ApplicationCommand{
		{Name: "status", Description: "Kelola pesan status server", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "add", Description: "Pasang pesan status permanen di channel ini"},
		}},
		{Name: "panel", Description: "Pasang panel kirim pengumuman"},
	}
	if _, err := s.ApplicationCommandBulkOverwrite(r.User.ID, b.cfg.GuildID, cmds); err != nil {
		log.Printf("register commands: %v", err)
	}
	b.updatePresence(context.Background())
}

func ephemeral(s *discordgo.Session, i *discordgo.InteractionCreate, text string) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: text, Flags: discordgo.MessageFlagsEphemeral},
	})
}

func (b *bot) allowedDest(channelID string) bool {
	for _, d := range b.cfg.Destinations {
		if d.ChannelID == channelID {
			return true
		}
	}
	return false
}

func (b *bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	// Every admin feature is checked here, on every step, not only when the button is shown.
	if !auth.IsAdmin(i.Member, b.cfg.AdminRoleIDs) {
		ephemeral(s, i, "Kamu tidak punya izin untuk ini.")
		return
	}
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.onCommand(s, i)
	case discordgo.InteractionMessageComponent:
		b.onComponent(s, i)
	case discordgo.InteractionModalSubmit:
		b.onModal(s, i)
	}
}

func (b *bot) onCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	d := i.ApplicationCommandData()
	switch d.Name {
	case "status":
		if len(d.Options) == 0 || d.Options[0].Name != "add" {
			return
		}
		// The game-server check can take up to 5 s, Discord only waits 3 s: acknowledge first.
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
		})
		done := func(text string) {
			_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &text})
		}
		e, comps := statusembed.Build(b.fetch(context.Background()), b.cfg.ConnectURL, time.Now())
		oldCh, oldMsg := b.st.StatusMessage()
		if _, err := b.postStatus(i.ChannelID, e, comps); err != nil {
			done("Gagal memasang status: " + err.Error())
			return
		}
		if oldMsg != "" {
			_ = s.ChannelMessageDelete(oldCh, oldMsg) // best effort: drop the previous copy
		}
		done("Pesan status terpasang dan akan diperbarui tiap menit.")
	case "panel":
		target := b.cfg.PanelChannelID
		if target == "" {
			target = i.ChannelID
		}
		_, err := s.ChannelMessageSendComplex(target, &discordgo.MessageSend{
			Embeds: []*discordgo.MessageEmbed{{Title: "Kirim pengumuman", Description: "Klik tombol di bawah untuk mengirim embed ke channel tujuan.", Color: 0x5865F2}},
			Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Kirim pengumuman", Style: discordgo.PrimaryButton, CustomID: btnOpen},
			}}},
		})
		if err != nil {
			ephemeral(s, i, "Gagal memasang panel: "+err.Error())
			return
		}
		ephemeral(s, i, "Panel terpasang.")
	}
}

func (b *bot) onComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {
	d := i.MessageComponentData()
	switch d.CustomID {
	case btnOpen:
		opts := make([]discordgo.SelectMenuOption, 0, len(b.cfg.Destinations))
		for _, dest := range b.cfg.Destinations {
			opts = append(opts, discordgo.SelectMenuOption{Label: dest.Label, Value: dest.ChannelID})
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: "Pilih channel tujuan:",
				Flags:   discordgo.MessageFlagsEphemeral,
				Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: selDest, Placeholder: "Tujuan", Options: opts},
				}}},
			},
		})
	case selDest:
		if len(d.Values) != 1 || !b.allowedDest(d.Values[0]) {
			ephemeral(s, i, "Tujuan tidak valid.")
			return
		}
		input := func(id, label string, style discordgo.TextInputStyle, required bool, max int) discordgo.MessageComponent {
			return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.TextInput{CustomID: id, Label: label, Style: style, Required: required, MaxLength: max},
			}}
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: modalPrefix + d.Values[0], Title: "Kirim pengumuman",
				Components: []discordgo.MessageComponent{
					input("title", "Judul", discordgo.TextInputShort, true, 256),
					input("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000),
					input("colour", "Warna (#RRGGBB, opsional)", discordgo.TextInputShort, false, 7),
					input("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500),
				},
			},
		})
	}
}

func modalValues(d discordgo.ModalSubmitInteractionData) map[string]string {
	v := map[string]string{}
	for _, row := range d.Components {
		r, ok := row.(*discordgo.ActionsRow)
		if !ok {
			continue
		}
		for _, c := range r.Components {
			if t, ok := c.(*discordgo.TextInput); ok {
				v[t.CustomID] = t.Value
			}
		}
	}
	return v
}

func (b *bot) onModal(s *discordgo.Session, i *discordgo.InteractionCreate) {
	d := i.ModalSubmitData()
	dest, ok := destinationFromCustomID(d.CustomID)
	if !ok || !b.allowedDest(dest) {
		ephemeral(s, i, "Tujuan tidak valid.")
		return
	}
	v := modalValues(d)
	e, err := relay.BuildEmbed(v["title"], v["body"], v["colour"], v["image"])
	if err != nil {
		ephemeral(s, i, err.Error())
		return
	}
	_, err = s.ChannelMessageSendComplex(dest, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{e}, AllowedMentions: &discordgo.MessageAllowedMentions{},
	})
	if err != nil {
		ephemeral(s, i, "Gagal mengirim (cek izin bot di channel tujuan): "+err.Error())
		return
	}
	ephemeral(s, i, "Terkirim ke <#"+dest+">.")
}
