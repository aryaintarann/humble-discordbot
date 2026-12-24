// Package bot wires discordgo to the status poller and the admin relay panel.
package bot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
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

	noPermission = "Kamu tidak punya izin untuk ini."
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

	stickies sync.Map   // channel ID -> *stickyChan
	ticketMu sync.Mutex // one open or close at a time, so a double click cannot make two tickets
}

func Run(ctx context.Context, token string, cfg config.Config, st *store.Store) error {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return err
	}
	// Guild messages only tell the sticky that a chat arrived; their text is not needed. No state is used, so skip every cache to save RAM.
	// Guild members is privileged: Discord refuses the connection until it is enabled in the Developer Portal.
	s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMembers | discordgo.IntentsGuildMessages | discordgo.IntentsGuildMessageReactions
	s.StateEnabled = false
	b := &bot{s: s, cfg: cfg, st: st, hc: &http.Client{Timeout: 5 * time.Second}}
	s.AddHandler(b.onReady)
	s.AddHandler(b.onInteraction)
	s.AddHandler(b.onRawEvent)
	s.AddHandler(b.onMessage)
	s.AddHandler(b.onMemberAdd)
	s.AddHandler(b.onReactionAdd)
	s.AddHandler(b.onReactionRemove)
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
	msgOpt := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "pesan", Description: "Link pesan (Copy Message Link)", Required: true}
	newMsgOpt := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "pesan", Description: "Teks pesan baru, atau link pesan yang sudah ada", Required: true}
	emoteOpt := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "emote", Description: "Satu emote", Required: true}
	cmds := []*discordgo.ApplicationCommand{
		{Name: "status", Description: "Kelola pesan status server", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "add", Description: "Pasang pesan status permanen di channel ini"},
		}},
		{Name: "panel", Description: "Pasang panel kirim pengumuman"},
		{Name: "sticky", Description: "Kelola sticky message di channel ini", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "set", Description: "Pasang atau edit sticky di channel ini"},
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "hapus", Description: "Hapus sticky di channel ini"},
		}},
		{Name: "welcome", Description: "Kelola sambutan untuk member baru", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "set", Description: "Pasang atau edit welcome di channel ini"},
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "test", Description: "Lihat contoh welcome, hanya terlihat olehmu"},
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "hapus", Description: "Matikan welcome"},
		}},
		{Name: "tiket", Description: "Kelola tiket bantuan", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "pasang", Description: "Pasang panel tiket di channel ini", Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionRole, Name: "staff", Description: "Role yang menangani tiket", Required: true},
				{Type: discordgo.ApplicationCommandOptionChannel, Name: "kategori", Description: "Kategori tempat tiket dibuat", Required: true,
					ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildCategory}},
				{Type: discordgo.ApplicationCommandOptionChannel, Name: "log", Description: "Channel transcript, sebaiknya khusus staff", Required: true,
					ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText}},
			}},
		}},
		{Name: "reactionrole", Description: "Kelola role lewat reaction", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "tambah", Description: "Pasang emote yang memberi role di sebuah pesan", Options: []*discordgo.ApplicationCommandOption{
				newMsgOpt, emoteOpt,
				{Type: discordgo.ApplicationCommandOptionRole, Name: "role", Description: "Role yang diberikan", Required: true},
			}},
			{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "hapus", Description: "Lepas emote dari sebuah pesan", Options: []*discordgo.ApplicationCommandOption{msgOpt, emoteOpt}},
		}},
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

// deferReply acknowledges now; the returned func fills in the private reply later.
func deferReply(s *discordgo.Session, i *discordgo.InteractionCreate) func(text string) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	})
	return func(text string) {
		_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &text})
	}
}

// allowedDest accepts only channels of our own guild, so a forged ID cannot reach another server.
func (b *bot) allowedDest(channelID string) bool {
	ch, err := b.s.Channel(channelID)
	return err == nil && ch.GuildID == b.cfg.GuildID
}

func (b *bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type == discordgo.InteractionModalSubmit {
		return // handled, with its own admin check, in onRawEvent
	}
	if isTicketButton(i) { // open to every member
		b.onTicketButton(s, i)
		return
	}
	// Every admin feature is checked here, on every step, not only when the button is shown.
	if !auth.IsAdmin(i.Member, b.cfg.AdminRoleIDs) {
		ephemeral(s, i, noPermission)
		return
	}
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.onCommand(s, i)
	case discordgo.InteractionMessageComponent:
		b.onComponent(s, i)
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
		done := deferReply(s, i)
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
	case "sticky":
		if len(d.Options) > 0 {
			b.onStickyCommand(s, i, d.Options[0].Name)
		}
	case "welcome":
		if len(d.Options) > 0 {
			b.onWelcomeCommand(s, i, d.Options[0].Name)
		}
	case "reactionrole":
		if len(d.Options) > 0 {
			b.onReactionRoleCommand(s, i, d.Options[0])
		}
	case "tiket":
		if len(d.Options) > 0 {
			b.onTicketCommand(s, i, d.Options[0])
		}
	case "panel":
		target := b.cfg.PanelChannelID
		if target == "" {
			target = i.ChannelID
		}
		_, err := s.ChannelMessageSendComplex(target, &discordgo.MessageSend{
			Embeds: []*discordgo.MessageEmbed{{Title: "Kirim pengumuman", Description: "Klik tombol di bawah untuk mengirim pesan ke channel tujuan.", Color: 0x5865F2}},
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

// buildMessage loads the current roles and channels so @RoleName and #channel-name in the text become tags.
func (b *bot) buildMessage(title, body, image string) (*discordgo.MessageSend, error) {
	roles, err := b.s.GuildRoles(b.cfg.GuildID)
	if err != nil {
		return nil, fmt.Errorf("Gagal mengambil daftar role: %w", err)
	}
	channels, err := b.s.GuildChannels(b.cfg.GuildID)
	if err != nil {
		return nil, fmt.Errorf("Gagal mengambil daftar channel: %w", err)
	}
	return relay.BuildMessage(title, body, image, roles, channels)
}

// attachImage has its own timeout: a picture can take longer than a status check.
func attachImage(m *discordgo.MessageSend, url string) error {
	if strings.TrimSpace(url) == "" {
		return nil
	}
	f, err := relay.FetchImage(&http.Client{Timeout: 20 * time.Second}, url)
	if err != nil {
		return err
	}
	m.Files = []*discordgo.File{f}
	return nil
}

// showModal opens the announcement form; t pre-fills it (empty for a blank form).
func showModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, t store.Template) {
	respondModal(s, i, modalPrefix+dest, "Kirim pengumuman",
		textField("title", "Judul", discordgo.TextInputShort, true, 256, t.Title),
		textField("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000, t.Body),
		roleField(),
		textField("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500, t.Image),
		textField("tpl", "Simpan sebagai template (nama, opsional)", discordgo.TextInputShort, false, 100, ""),
	)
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
	respondModal(s, i, modalTplPre+dest, "Tambah template",
		textField("name", "Nama template (nama sama = timpa)", discordgo.TextInputShort, true, 100, ""),
		textField("title", "Judul", discordgo.TextInputShort, true, 256, ""),
		textField("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000, ""),
		roleField(),
		textField("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500, ""),
	)
}

func (b *bot) onModal(s *discordgo.Session, i *discordgo.InteractionCreate, d modalData) {
	if dest, ok := strings.CutPrefix(d.CustomID, modalTplPre); ok {
		b.onTplModal(s, i, dest, d.values(b.cfg.GuildID))
		return
	}
	if dest, ok := strings.CutPrefix(d.CustomID, modalStickyPre); ok {
		b.onStickyModal(s, i, dest, d.values(b.cfg.GuildID))
		return
	}
	if dest, ok := strings.CutPrefix(d.CustomID, modalWelcomePre); ok {
		b.onWelcomeModal(s, i, dest, d.values(b.cfg.GuildID))
		return
	}
	dest, ok := destinationFromCustomID(d.CustomID)
	if !ok || !b.allowedDest(dest) {
		ephemeral(s, i, "Tujuan tidak valid.")
		return
	}
	v := d.values(b.cfg.GuildID)
	m, err := b.buildMessage(v["title"], v["body"], v["image"])
	if err != nil {
		ephemeral(s, i, err.Error())
		return
	}
	// The image can take longer than the 3 s Discord waits: acknowledge first.
	done := deferReply(s, i)
	if err := attachImage(m, v["image"]); err != nil {
		done(err.Error())
		return
	}
	if _, err = s.ChannelMessageSendComplex(dest, m); err != nil {
		done("Gagal mengirim (cek izin bot di channel tujuan): " + err.Error())
		return
	}
	msg := "Terkirim ke <#" + dest + ">."
	if name := strings.TrimSpace(v["tpl"]); name != "" {
		t := store.Template{Name: name, ChannelID: dest, Title: v["title"], Body: v["body"], Image: v["image"]}
		if err := b.st.SaveTemplate(t); err != nil {
			msg += " Template gagal disimpan: " + err.Error()
		} else {
			msg += ` Template "` + name + `" disimpan.`
		}
	}
	done(msg)
}

func (b *bot) onTplModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, v map[string]string) {
	name := strings.TrimSpace(v["name"])
	if name == "" || !b.allowedDest(dest) {
		ephemeral(s, i, "Nama atau tujuan tidak valid.")
		return
	}
	if _, err := b.buildMessage(v["title"], v["body"], v["image"]); err != nil {
		ephemeral(s, i, err.Error()) // same checks as sending, so a saved template always works
		return
	}
	t := store.Template{Name: name, ChannelID: dest, Title: v["title"], Body: v["body"], Image: v["image"]}
	if err := b.st.SaveTemplate(t); err != nil {
		ephemeral(s, i, "Gagal menyimpan: "+err.Error())
		return
	}
	ephemeral(s, i, `Template "`+name+`" tersimpan.`)
}
