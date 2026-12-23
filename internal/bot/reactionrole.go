package bot

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// staffPermissions must never be handed out by a public reaction.
const staffPermissions = discordgo.PermissionAdministrator | discordgo.PermissionManageGuild | discordgo.PermissionManageRoles |
	discordgo.PermissionManageChannels | discordgo.PermissionManageWebhooks | discordgo.PermissionManageGuildExpressions |
	discordgo.PermissionManageEvents | discordgo.PermissionManageMessages | discordgo.PermissionManageThreads |
	discordgo.PermissionManageNicknames | discordgo.PermissionKickMembers | discordgo.PermissionBanMembers |
	discordgo.PermissionModerateMembers | discordgo.PermissionViewAuditLogs | discordgo.PermissionVoiceMuteMembers |
	discordgo.PermissionVoiceDeafenMembers | discordgo.PermissionVoiceMoveMembers

var (
	messageLink = regexp.MustCompile(`^https://(?:\w+\.)?discord(?:app)?\.com/channels/(\d+)/(\d+)/(\d+)$`)
	customEmoji = regexp.MustCompile(`^<a?:(\w+):(\d+)>$`)
)

func parseMessageLink(link, guildID string) (channelID, messageID string, ok bool) {
	m := messageLink.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil || m[1] != guildID {
		return "", "", false
	}
	return m[2], m[3], true
}

// parseEmoji returns the form the reaction API wants and the key used in the store.
func parseEmoji(text string) (api, key string) {
	text = strings.TrimSpace(text)
	if m := customEmoji.FindStringSubmatch(text); m != nil {
		return m[1] + ":" + m[2], m[2]
	}
	return text, emojiKey(discordgo.Emoji{Name: text})
}

// emojiKey ignores the invisible variation selector, which is not always present on the same emoji.
func emojiKey(e discordgo.Emoji) string {
	if e.ID != "" {
		return e.ID
	}
	return strings.ReplaceAll(e.Name, "\uFE0F", "")
}

// checkReactionRole refuses roles that are unsafe to give away or that the bot cannot give.
func checkReactionRole(roleID, guildID string, roles []*discordgo.Role, botRoles, adminRoles []string) error {
	var role *discordgo.Role
	var perms int64
	top := 0
	for _, r := range roles {
		if r.ID == roleID {
			role = r
		}
		if r.ID == guildID || slices.Contains(botRoles, r.ID) { // the @everyone role has the guild's ID
			perms |= r.Permissions
			top = max(top, r.Position)
		}
	}
	switch {
	case role == nil || role.ID == guildID:
		return errors.New("Role tidak valid.")
	case role.Managed:
		return errors.New("Role itu milik bot atau integrasi, tidak bisa dibagikan.")
	case role.Permissions&staffPermissions != 0 || slices.Contains(adminRoles, role.ID):
		return errors.New("Role itu punya izin admin atau moderasi, tidak boleh dibagikan lewat reaction.")
	case perms&(discordgo.PermissionManageRoles|discordgo.PermissionAdministrator) == 0:
		return errors.New("Bot belum punya izin Manage Roles.")
	case role.Position >= top:
		return errors.New("Posisi role bot harus di atas role itu. Geser di Server Settings > Roles.")
	}
	return nil
}

func (b *bot) onReactionAdd(s *discordgo.Session, r *discordgo.MessageReactionAdd) {
	b.applyReaction(r.MessageReaction, s.GuildMemberRoleAdd)
}

func (b *bot) onReactionRemove(s *discordgo.Session, r *discordgo.MessageReactionRemove) {
	b.applyReaction(r.MessageReaction, s.GuildMemberRoleRemove)
}

func (b *bot) applyReaction(r *discordgo.MessageReaction, apply func(guildID, userID, roleID string, _ ...discordgo.RequestOption) error) {
	role, ok := b.st.ReactionRole(r.MessageID, emojiKey(r.Emoji))
	if !ok || r.UserID == b.s.State.User.ID {
		return
	}
	if err := apply(b.cfg.GuildID, r.UserID, role); err != nil && !isNotFound(err) { // not found: the member left
		log.Printf("reaction role %s: %v", role, err)
	}
}

func (b *bot) onReactionRoleCommand(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	v := map[string]string{}
	for _, o := range sub.Options {
		v[o.Name], _ = o.Value.(string)
	}
	channelID, messageID, ok := parseMessageLink(v["pesan"], b.cfg.GuildID)
	newText := ""
	if !ok && sub.Name == "tambah" && !strings.HasPrefix(strings.TrimSpace(v["pesan"]), "http") { // plain text: the bot posts it here
		newText, channelID, ok = v["pesan"], i.ChannelID, true
	}
	if !ok {
		ephemeral(s, i, "Link pesan tidak valid. Klik kanan pesan di server ini, lalu Copy Message Link. Saat tambah, kolom pesan juga boleh diisi teks untuk membuat pesan baru.")
		return
	}
	api, key := parseEmoji(v["emote"])
	done := deferReply(s, i)
	switch sub.Name {
	case "tambah":
		messageID, err := b.addReactionRole(channelID, messageID, newText, api, key, v["role"])
		if err != nil {
			done(err.Error())
			return
		}
		done(fmt.Sprintf("Terpasang: %s memberi role <@&%s>.\nUntuk menambah emote lain, pakai link ini di kolom pesan: https://discord.com/channels/%s/%s/%s",
			v["emote"], v["role"], b.cfg.GuildID, channelID, messageID))
	case "hapus":
		ok, err := b.st.DeleteReactionRole(messageID, key)
		if err != nil {
			done("Gagal menyimpan: " + err.Error())
			return
		}
		if !ok {
			done("Emote itu tidak terpasang di pesan tersebut.")
			return
		}
		if err := s.MessageReactionRemove(channelID, messageID, api, "@me"); err != nil && !isNotFound(err) {
			done("Reaction role dihapus, tetapi emote bot gagal dicabut: " + err.Error())
			return
		}
		done("Reaction role dihapus. Role yang sudah dimiliki member tetap ada.")
	}
}

// addReactionRole posts newText first when it is set, and returns the ID of the message that carries the emoji.
func (b *bot) addReactionRole(channelID, messageID, newText, api, key, roleID string) (string, error) {
	if !b.allowedDest(channelID) {
		return "", errors.New("Channel pesan itu tidak valid atau tidak bisa dilihat bot.")
	}
	if t, ok := b.st.Sticky(channelID); ok && t.MessageID == messageID {
		return "", errors.New("Sticky tidak bisa dipakai: pesannya selalu dikirim ulang sehingga reaction hilang.")
	}
	roles, err := b.s.GuildRoles(b.cfg.GuildID)
	if err != nil {
		return "", fmt.Errorf("Gagal mengambil daftar role: %w", err)
	}
	me, err := b.s.GuildMember(b.cfg.GuildID, b.s.State.User.ID)
	if err != nil {
		return "", fmt.Errorf("Gagal mengambil role bot: %w", err)
	}
	if err := checkReactionRole(roleID, b.cfg.GuildID, roles, me.Roles, b.cfg.AdminRoleIDs); err != nil {
		return "", err
	}
	if newText != "" {
		sent, err := b.s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
			Content: newText, AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}, // never pings
		})
		if err != nil {
			return "", fmt.Errorf("Gagal mengirim pesan (cek izin bot di channel ini): %w", err)
		}
		messageID = sent.ID
	}
	// React first: Discord then checks that the message and the emoji exist.
	if err := b.s.MessageReactionAdd(channelID, messageID, api); err != nil {
		if newText != "" {
			_ = b.s.ChannelMessageDelete(channelID, messageID) // best effort: leave no message without its emoji
		}
		return "", fmt.Errorf("Gagal memasang emote (cek emote, link pesan, serta izin Add Reactions dan Read Message History): %w", err)
	}
	if err := b.st.SetReactionRole(messageID, key, roleID); err != nil {
		return "", fmt.Errorf("Gagal menyimpan: %w", err)
	}
	return messageID, nil
}
