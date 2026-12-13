package bot

import (
	"log"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/relay"
)

const (
	btnNotify     = "notify_open"
	selNotifyUp   = "notify_up"
	selNotifyDown = "notify_down"
)

// announce sends the template chosen for this transition to the template's own channel.
func (b *bot) announce(online bool) {
	up, down := b.st.Notify()
	name := down
	if online {
		name = up
	}
	for _, t := range b.st.Templates() {
		if t.Name != name {
			continue
		}
		e, err := relay.BuildEmbed(t.Title, t.Body, t.Colour, t.Image)
		if err == nil {
			relay.WithBrand(e, b.cfg.LogoURL)
			_, err = b.s.ChannelMessageSendComplex(t.ChannelID, &discordgo.MessageSend{
				Embeds: []*discordgo.MessageEmbed{e}, AllowedMentions: &discordgo.MessageAllowedMentions{},
			})
		}
		if err != nil {
			log.Printf("notify %q: %v", name, err)
		}
		return
	}
}

// notifyView lets an admin pick the template per transition; picking nothing turns it off.
func (b *bot) notifyView() *discordgo.InteractionResponseData {
	up, down := b.st.Notify()
	tpls := b.st.Templates()
	menu := func(id, placeholder, current string) discordgo.MessageComponent {
		none := 0
		opts := make([]discordgo.SelectMenuOption, len(tpls))
		for n, t := range tpls {
			opts[n] = discordgo.SelectMenuOption{Label: t.Name, Value: t.Name, Default: t.Name == current}
		}
		return discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.SelectMenu{
			MenuType: discordgo.StringSelectMenu, CustomID: id, Placeholder: placeholder, MinValues: &none, MaxValues: 1, Options: opts,
		}}}
	}
	return &discordgo.InteractionResponseData{
		Content: "Menu atas: template saat server **hidup**. Menu bawah: saat server **mati**.\n" +
			"Pesan dikirim ke channel milik template. Kosongkan pilihan untuk mematikan.",
		Embeds: []*discordgo.MessageEmbed{},
		Components: []discordgo.MessageComponent{
			menu(selNotifyUp, "Server hidup: tidak dikirim", up),
			menu(selNotifyDown, "Server mati: tidak dikirim", down),
		},
	}
}
