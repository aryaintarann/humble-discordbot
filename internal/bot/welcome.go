package bot

import (
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/store"
)

const (
	modalWelcomePre = "welcome_modal:"
	longestID       = "99999999999999999999" // a user ID has at most 20 digits
)

func (b *bot) onMemberAdd(_ *discordgo.Session, m *discordgo.GuildMemberAdd) {
	w := b.st.Welcome()
	if w.ChannelID == "" || m.GuildID != b.cfg.GuildID || m.User == nil || m.User.Bot {
		return
	}
	msg, err := b.buildWelcome(w, m.User.ID)
	if err == nil {
		_, err = b.s.ChannelMessageSendComplex(w.ChannelID, msg)
	}
	if err != nil {
		log.Printf("welcome: %v", err)
	}
}

// buildWelcome tags the new member in place of {user} and notifies nobody else.
func (b *bot) buildWelcome(w store.Welcome, userID string) (*discordgo.MessageSend, error) {
	r := strings.NewReplacer("{user}", "<@"+userID+">")
	m, err := b.buildMessage(r.Replace(w.Title), r.Replace(w.Body), "")
	if err != nil {
		return nil, err
	}
	m.AllowedMentions = &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Users: []string{userID}}
	return m, nil
}

func (b *bot) onWelcomeCommand(s *discordgo.Session, i *discordgo.InteractionCreate, sub string) {
	w := b.st.Welcome()
	switch sub {
	case "set":
		respondModal(s, i, modalWelcomePre+i.ChannelID, "Welcome message",
			textField("title", "Judul", discordgo.TextInputShort, true, 256, w.Title),
			textField("body", "Isi: {user} = member baru, #nama-channel", discordgo.TextInputParagraph, true, 4000, w.Body),
		)
	case "test":
		if w.ChannelID == "" {
			ephemeral(s, i, "Welcome belum dipasang.")
			return
		}
		m, err := b.buildWelcome(w, i.Member.User.ID)
		if err != nil {
			ephemeral(s, i, err.Error())
			return
		}
		ephemeral(s, i, m.Content)
	case "hapus":
		if w.ChannelID == "" {
			ephemeral(s, i, "Welcome belum dipasang.")
			return
		}
		if err := b.st.SetWelcome(store.Welcome{}); err != nil {
			ephemeral(s, i, "Gagal menyimpan: "+err.Error())
			return
		}
		ephemeral(s, i, "Welcome dimatikan.")
	}
}

func (b *bot) onWelcomeModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, v map[string]string) {
	if !b.allowedDest(dest) {
		ephemeral(s, i, "Tujuan tidak valid.")
		return
	}
	w := store.Welcome{ChannelID: dest, Title: v["title"], Body: v["body"]}
	// Same checks as sending, with the longest possible tag, so a saved welcome fits for every member.
	if _, err := b.buildWelcome(w, longestID); err != nil {
		ephemeral(s, i, err.Error())
		return
	}
	if err := b.st.SetWelcome(w); err != nil {
		ephemeral(s, i, "Gagal menyimpan: "+err.Error())
		return
	}
	ephemeral(s, i, "Welcome terpasang di <#"+dest+">. Ketik `/welcome test` untuk melihat contohnya.")
}
