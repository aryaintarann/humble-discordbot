// Package bot wires discordgo to the status poller and the admin relay panel.
package bot

import (
	"context"
	"errors"
	"fmt"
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
	selTpl      = "relay_tpl"
	btnManage   = "tpl_manage"
	btnTplAdd   = "tpl_add"
	btnTplDel   = "tpl_del"
	selTplAdd   = "tpl_add_dest"
	selTplDel   = "tpl_del_sel"
	modalTplPre = "tpl_modal:"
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
	var w watcher
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-presenceTick.C:
			if st := b.updatePresence(ctx); w.observe(st.Online) {
				b.announce(st.Online)
			}
		case <-embedTick.C:
			b.updateStatusMessage(ctx)
		}
	}
}

func (b *bot) fetch(ctx context.Context) gameapi.Status {
	return gameapi.Fetch(ctx, b.hc, b.cfg.ServerURL)
}

// Sent every tick, not only on change: a gateway reconnect drops the presence.
func (b *bot) updatePresence(ctx context.Context) gameapi.Status {
	st := b.fetch(ctx)
	status := "online"
	if !st.Online {
		status = "dnd" // red dot on the bot's avatar
	}
	err := b.s.UpdateStatusComplex(discordgo.UpdateStatusData{
		Status: status,
		Activities: []*discordgo.Activity{{
			Name: "Custom Status", Type: discordgo.ActivityTypeCustom, State: presence.Line(st),
		}},
	})
	if err != nil {
		log.Printf("presence: %v", err)
	}
	return st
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
	e, comps := statusembed.Build(b.fetch(ctx), b.cfg.Connects, time.Now())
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

// allowedDest accepts only channels of our own guild, so a forged ID cannot reach another server.
func (b *bot) allowedDest(channelID string) bool {
	ch, err := b.s.Channel(channelID)
	return err == nil && ch.GuildID == b.cfg.GuildID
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
		e, comps := statusembed.Build(b.fetch(context.Background()), b.cfg.Connects, time.Now())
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
				discordgo.Button{Label: "Kelola template", Style: discordgo.SecondaryButton, CustomID: btnManage},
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
		rows := []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{MenuType: discordgo.ChannelSelectMenu, CustomID: selDest, Placeholder: "Pilih channel tujuan",
				ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews}},
		}}}
		if tpls := b.st.Templates(); len(tpls) > 0 {
			opts := make([]discordgo.SelectMenuOption, len(tpls))
			for n, t := range tpls {
				opts[n] = discordgo.SelectMenuOption{Label: t.Name, Value: t.Name}
			}
			rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: selTpl, Placeholder: "...atau pakai template", Options: opts},
			}})
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{Content: "Pilih channel tujuan, atau pilih template:", Flags: discordgo.MessageFlagsEphemeral, Components: rows},
		})
	case selDest:
		if len(d.Values) != 1 || !b.allowedDest(d.Values[0]) {
			ephemeral(s, i, "Tujuan tidak valid.")
			return
		}
		showModal(s, i, d.Values[0], store.Template{})
	case btnManage:
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource, Data: b.manageView(),
		})
	case btnNotify:
		if len(b.st.Templates()) == 0 {
			ephemeral(s, i, "Belum ada template. Buat dulu lewat tombol Tambah.")
			return
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage, Data: b.notifyView(),
		})
	case selNotifyUp, selNotifyDown:
		name := ""
		if len(d.Values) == 1 {
			name = d.Values[0]
		}
		if err := b.st.SetNotify(d.CustomID == selNotifyUp, name); err != nil {
			ephemeral(s, i, "Gagal menyimpan: "+err.Error())
			return
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage, Data: b.notifyView(),
		})
	case btnTplAdd:
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage,
			Data: &discordgo.InteractionResponseData{Content: "Pilih channel tujuan template:", Embeds: []*discordgo.MessageEmbed{},
				Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.SelectMenu{MenuType: discordgo.ChannelSelectMenu, CustomID: selTplAdd, Placeholder: "Pilih channel",
						ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews}},
				}}}},
		})
	case selTplAdd:
		if len(d.Values) != 1 || !b.allowedDest(d.Values[0]) {
			ephemeral(s, i, "Tujuan tidak valid.")
			return
		}
		showTplModal(s, i, d.Values[0])
	case btnTplDel:
		tpls := b.st.Templates()
		if len(tpls) == 0 {
			ephemeral(s, i, "Belum ada template.")
			return
		}
		opts := make([]discordgo.SelectMenuOption, len(tpls))
		for n, t := range tpls {
			opts[n] = discordgo.SelectMenuOption{Label: t.Name, Value: t.Name}
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage,
			Data: &discordgo.InteractionResponseData{Content: "Pilih template yang dihapus:", Embeds: []*discordgo.MessageEmbed{},
				Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: selTplDel, Placeholder: "Pilih template", Options: opts},
				}}}},
		})
	case selTplDel:
		if len(d.Values) != 1 {
			return
		}
		ok, err := b.st.DeleteTemplate(d.Values[0])
		msg := `Template "` + d.Values[0] + `" dihapus.`
		if err != nil {
			msg = "Gagal menghapus: " + err.Error()
		} else if !ok {
			msg = "Template tidak ditemukan."
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage,
			Data: &discordgo.InteractionResponseData{Content: msg, Embeds: []*discordgo.MessageEmbed{}, Components: []discordgo.MessageComponent{}},
		})
	case selTpl:
		if len(d.Values) == 1 {
			for _, t := range b.st.Templates() {
				if t.Name == d.Values[0] {
					showModal(s, i, t.ChannelID, t)
					return
				}
			}
		}
		ephemeral(s, i, "Template tidak ditemukan.")
	}
}

// showModal opens the announcement form; t pre-fills it (empty for a blank form).
func showModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, t store.Template) {
	input := func(id, label string, style discordgo.TextInputStyle, required bool, max int, value string) discordgo.MessageComponent {
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.TextInput{CustomID: id, Label: label, Style: style, Required: required, MaxLength: max, Value: value},
		}}
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: modalPrefix + dest, Title: "Kirim pengumuman",
			Components: []discordgo.MessageComponent{
				input("title", "Judul", discordgo.TextInputShort, true, 256, t.Title),
				input("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000, t.Body),
				input("colour", "Warna (#RRGGBB, opsional)", discordgo.TextInputShort, false, 7, t.Colour),
				input("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500, t.Image),
				input("tpl", "Simpan sebagai template (nama, opsional)", discordgo.TextInputShort, false, 100, ""),
			},
		},
	})
}

// manageView lists the saved templates with Tambah / Hapus buttons.
func (b *bot) manageView() *discordgo.InteractionResponseData {
	tpls := b.st.Templates()
	var sb strings.Builder
	for _, t := range tpls {
		fmt.Fprintf(&sb, "• **%s** → <#%s>\n", t.Name, t.ChannelID)
	}
	if sb.Len() == 0 {
		sb.WriteString("Belum ada template.")
	}
	btns := []discordgo.MessageComponent{discordgo.Button{Label: "Tambah", Style: discordgo.SuccessButton, CustomID: btnTplAdd}}
	if len(tpls) > 0 {
		btns = append(btns, discordgo.Button{Label: "Hapus", Style: discordgo.DangerButton, CustomID: btnTplDel},
			discordgo.Button{Label: "Notifikasi server", Style: discordgo.PrimaryButton, CustomID: btnNotify})
	}
	return &discordgo.InteractionResponseData{
		Flags:      discordgo.MessageFlagsEphemeral,
		Embeds:     []*discordgo.MessageEmbed{{Title: fmt.Sprintf("Template (%d/%d)", len(tpls), store.MaxTemplates), Description: sb.String(), Color: 0x5865F2}},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: btns}},
	}
}

func showTplModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string) {
	input := func(id, label string, style discordgo.TextInputStyle, required bool, max int) discordgo.MessageComponent {
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.TextInput{CustomID: id, Label: label, Style: style, Required: required, MaxLength: max},
		}}
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID: modalTplPre + dest, Title: "Tambah template",
			Components: []discordgo.MessageComponent{
				input("name", "Nama template (nama sama = timpa)", discordgo.TextInputShort, true, 100),
				input("title", "Judul", discordgo.TextInputShort, true, 256),
				input("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000),
				input("colour", "Warna (#RRGGBB, opsional)", discordgo.TextInputShort, false, 7),
				input("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500),
			},
		},
	})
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
	if dest, ok := strings.CutPrefix(d.CustomID, modalTplPre); ok {
		b.onTplModal(s, i, dest, modalValues(d))
		return
	}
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
	relay.WithBrand(e, b.cfg.LogoURL)
	_, err = s.ChannelMessageSendComplex(dest, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{e}, AllowedMentions: &discordgo.MessageAllowedMentions{},
	})
	if err != nil {
		ephemeral(s, i, "Gagal mengirim (cek izin bot di channel tujuan): "+err.Error())
		return
	}
	msg := "Terkirim ke <#" + dest + ">."
	if name := strings.TrimSpace(v["tpl"]); name != "" {
		t := store.Template{Name: name, ChannelID: dest, Title: v["title"], Body: v["body"], Colour: v["colour"], Image: v["image"]}
		if err := b.st.SaveTemplate(t); err != nil {
			msg += " Template gagal disimpan: " + err.Error()
		} else {
			msg += ` Template "` + name + `" disimpan.`
		}
	}
	ephemeral(s, i, msg)
}

func (b *bot) onTplModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, v map[string]string) {
	name := strings.TrimSpace(v["name"])
	if name == "" || !b.allowedDest(dest) {
		ephemeral(s, i, "Nama atau tujuan tidak valid.")
		return
	}
	if _, err := relay.BuildEmbed(v["title"], v["body"], v["colour"], v["image"]); err != nil {
		ephemeral(s, i, err.Error()) // same checks as sending, so a saved template always works
		return
	}
	t := store.Template{Name: name, ChannelID: dest, Title: v["title"], Body: v["body"], Colour: v["colour"], Image: v["image"]}
	if err := b.st.SaveTemplate(t); err != nil {
		ephemeral(s, i, "Gagal menyimpan: "+err.Error())
		return
	}
	ephemeral(s, i, `Template "`+name+`" tersimpan.`)
}
