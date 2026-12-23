package bot

import (
	"log"

	"github.com/bwmarrin/discordgo"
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
		m, err := b.buildMessage(t.Title, t.Body, t.Image)
		if err == nil {
			if imgErr := attachImage(m, t.Image); imgErr != nil { // the notice matters more than its picture
				log.Printf("notify %q: %v", name, imgErr)
			}
			_, err = b.s.ChannelMessageSendComplex(t.ChannelID, m)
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
