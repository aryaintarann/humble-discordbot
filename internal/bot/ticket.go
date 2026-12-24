package bot

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/auth"
	"humblebot/internal/store"
)

const (
	btnTicketOpen    = "ticket_open"
	btnTicketClose   = "ticket_close"
	btnTicketConfirm = "ticket_close_yes"

	ticketAccess = discordgo.PermissionViewChannel | discordgo.PermissionSendMessages | discordgo.PermissionReadMessageHistory |
		discordgo.PermissionAttachFiles | discordgo.PermissionEmbedLinks

	// Application flags for the Message Content intent (verified and unverified bots); discordgo v0.29 has no names for them.
	messageContentFlags = 1<<18 | 1<<19
)

var errNoMessageContent = errors.New("Message Content Intent belum aktif, transcript akan kosong. Aktifkan di Discord Developer Portal > Bot.")

func (b *bot) checkMessageContent() error {
	app, err := b.s.Application("@me")
	if err != nil {
		return fmt.Errorf("Gagal memeriksa intent bot: %w", err)
	}
	if app.Flags&messageContentFlags == 0 {
		return errNoMessageContent
	}
	return nil
}

func (b *bot) onTicketCommand(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if sub.Name != "pasang" {
		return
	}
	v := map[string]string{}
	for _, o := range sub.Options {
		v[o.Name], _ = o.Value.(string)
	}
	done := deferReply(s, i)
	if err := b.setupTicket(i.ChannelID, store.TicketConfig{StaffRoleID: v["staff"], CategoryID: v["kategori"], LogChannelID: v["log"]}); err != nil {
		done(err.Error())
		return
	}
	done("Panel tiket terpasang. Pastikan channel log hanya bisa dilihat staff.")
}

func (b *bot) setupTicket(panelChannel string, c store.TicketConfig) error {
	if c.StaffRoleID == b.cfg.GuildID { // the @everyone role has the guild's ID
		return errors.New("Role staff tidak boleh @everyone: semua tiket jadi terlihat semua orang.")
	}
	if !b.allowedDest(c.CategoryID) || !b.allowedDest(c.LogChannelID) {
		return errors.New("Kategori atau channel log tidak valid atau tidak bisa dilihat bot.")
	}
	if err := b.checkMessageContent(); err != nil {
		return err
	}
	if _, err := b.s.ChannelMessageSend(c.LogChannelID, "Transcript tiket akan dikirim ke channel ini."); err != nil {
		return fmt.Errorf("Gagal mengirim ke channel log (cek izin bot): %w", err)
	}
	if err := b.st.SetTicketConfig(c); err != nil {
		return fmt.Errorf("Gagal menyimpan: %w", err)
	}
	_, err := b.s.ChannelMessageSendComplex(panelChannel, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{Title: "Butuh bantuan?", Description: "Klik tombol di bawah untuk membuat tiket. Hanya kamu dan staff yang bisa melihatnya.", Color: 0x5865F2}},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Buat tiket", Style: discordgo.PrimaryButton, CustomID: btnTicketOpen},
		}}},
	})
	if err != nil {
		return fmt.Errorf("Gagal memasang panel: %w", err)
	}
	return nil
}

func isTicketButton(i *discordgo.InteractionCreate) bool {
	if i.Type != discordgo.InteractionMessageComponent {
		return false
	}
	switch i.MessageComponentData().CustomID {
	case btnTicketOpen, btnTicketClose, btnTicketConfirm:
		return true
	}
	return false
}

// onTicketButton is the only interaction open to every member; closing has its own check.
func (b *bot) onTicketButton(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Member == nil || i.Member.User == nil {
		return
	}
	switch i.MessageComponentData().CustomID {
	case btnTicketOpen:
		done := deferReply(s, i)
		ch, err := b.openTicket(i.Member.User)
		if err != nil {
			done(err.Error())
			return
		}
		done("Tiketmu: <#" + ch + ">")
	case btnTicketClose:
		if !b.canCloseTicket(i.ChannelID, i.Member) {
			ephemeral(s, i, noPermission)
			return
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: "Tutup tiket ini? Channel dihapus dan teks chat dikirim ke log. File dan gambar tidak ikut tersimpan.",
				Flags:   discordgo.MessageFlagsEphemeral,
				Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.Button{Label: "Ya, tutup", Style: discordgo.DangerButton, CustomID: btnTicketConfirm},
				}}},
			},
		})
	case btnTicketConfirm:
		if !b.canCloseTicket(i.ChannelID, i.Member) {
			ephemeral(s, i, noPermission)
			return
		}
		done := deferReply(s, i)
		if err := b.closeTicket(i.ChannelID, i.Member.User); err != nil {
			done(err.Error())
		}
	}
}

func (b *bot) canCloseTicket(channelID string, m *discordgo.Member) bool {
	owner, ok := b.st.TicketOwner(channelID)
	return ok && (owner == m.User.ID || slices.Contains(m.Roles, b.st.TicketConfig().StaffRoleID) || auth.IsAdmin(m, b.cfg.AdminRoleIDs))
}

// openTicket returns the member's ticket channel, creating it unless one is still open.
func (b *bot) openTicket(u *discordgo.User) (string, error) {
	// shortcut: one lock for all tickets, so a long transcript delays other tickets; lock per user if that is ever noticed.
	b.ticketMu.Lock()
	defer b.ticketMu.Unlock()
	c := b.st.TicketConfig()
	if c.CategoryID == "" {
		return "", errors.New("Tiket belum diatur.")
	}
	if old, ok := b.st.TicketOf(u.ID); ok {
		_, err := b.s.Channel(old)
		if err == nil {
			return old, nil
		}
		if !isNotFound(err) {
			return "", fmt.Errorf("Gagal memeriksa tiket lama: %w", err)
		}
		if err := b.st.DeleteTicket(old); err != nil { // someone deleted the channel by hand
			return "", fmt.Errorf("Gagal menyimpan: %w", err)
		}
	}
	member, role := discordgo.PermissionOverwriteTypeMember, discordgo.PermissionOverwriteTypeRole
	ch, err := b.s.GuildChannelCreateComplex(b.cfg.GuildID, discordgo.GuildChannelCreateData{
		Name: "tiket-" + u.Username, Type: discordgo.ChannelTypeGuildText, ParentID: c.CategoryID,
		PermissionOverwrites: []*discordgo.PermissionOverwrite{
			{ID: b.cfg.GuildID, Type: role, Deny: discordgo.PermissionViewChannel},
			{ID: c.StaffRoleID, Type: role, Allow: ticketAccess},
			{ID: u.ID, Type: member, Allow: ticketAccess},
			{ID: b.s.State.User.ID, Type: member, Allow: ticketAccess},
		},
	})
	if err != nil {
		return "", fmt.Errorf("Gagal membuat tiket (cek izin Manage Channels bot, maks 50 channel per kategori): %w", err)
	}
	if err = b.st.SetTicket(ch.ID, u.ID); err == nil {
		_, err = b.s.ChannelMessageSendComplex(ch.ID, &discordgo.MessageSend{
			Content:         fmt.Sprintf("Halo <@%s>, jelaskan keperluanmu di sini. <@&%s> akan segera membantu.", u.ID, c.StaffRoleID),
			AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{u.ID}, Roles: []string{c.StaffRoleID}},
			Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Tutup tiket", Style: discordgo.DangerButton, CustomID: btnTicketClose},
			}}},
		})
	}
	if err != nil { // leave no ticket without its close button
		if _, delErr := b.s.ChannelDelete(ch.ID); delErr != nil {
			log.Printf("ticket cleanup: %v", delErr)
		}
		_ = b.st.DeleteTicket(ch.ID)
		return "", fmt.Errorf("Gagal menyiapkan tiket: %w", err)
	}
	return ch.ID, nil
}

// closeTicket deletes the channel only after its transcript has reached the log channel.
func (b *bot) closeTicket(channelID string, by *discordgo.User) error {
	b.ticketMu.Lock()
	defer b.ticketMu.Unlock()
	owner, ok := b.st.TicketOwner(channelID)
	if !ok {
		return errors.New("Tiket ini sudah ditutup.")
	}
	if err := b.checkMessageContent(); err != nil {
		return err
	}
	var msgs []*discordgo.Message // newest first
	before := ""
	for {
		page, err := b.s.ChannelMessages(channelID, 100, before, "", "")
		if err != nil {
			return fmt.Errorf("Gagal membaca chat, tiket tidak dihapus: %w", err)
		}
		msgs = append(msgs, page...)
		if len(page) < 100 {
			break
		}
		before = page[len(page)-1].ID
	}
	_, err := b.s.ChannelMessageSendComplex(b.st.TicketConfig().LogChannelID, &discordgo.MessageSend{
		Content:         fmt.Sprintf("Tiket <@%s> ditutup oleh <@%s>.", owner, by.ID),
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
		Files:           []*discordgo.File{{Name: "tiket-" + channelID + ".txt", ContentType: "text/plain; charset=utf-8", Reader: strings.NewReader(transcript(msgs))}},
	})
	if err != nil {
		return fmt.Errorf("Gagal mengirim transcript, tiket tidak dihapus: %w", err)
	}
	if _, err := b.s.ChannelDelete(channelID); err != nil && !isNotFound(err) {
		return fmt.Errorf("Transcript terkirim, tetapi channel gagal dihapus: %w", err)
	}
	if err := b.st.DeleteTicket(channelID); err != nil {
		log.Printf("ticket close: %v", err)
	}
	return nil
}

// transcript turns messages, newest first as Discord returns them, into text with the oldest on top.
func transcript(msgs []*discordgo.Message) string {
	var sb strings.Builder
	for _, m := range slices.Backward(msgs) {
		name := "?"
		if m.Author != nil {
			name = m.Author.Username + " (" + m.Author.ID + ")"
		}
		fmt.Fprintf(&sb, "[%s UTC] %s: %s\n", m.Timestamp.UTC().Format(time.DateTime), name, m.Content)
		for _, a := range m.Attachments {
			fmt.Fprintf(&sb, "    [file: %s]\n", a.Filename)
		}
	}
	return sb.String()
}
