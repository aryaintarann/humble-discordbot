// Package relay validates admin input and builds the plain chat message to post.
package relay

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

const maxContent = 2000 // Discord's limit for a plain message

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

type tag struct{ name, mention string }

// tagRoles turns each @RoleName into a mention of the role.
func tagRoles(text string, roles []*discordgo.Role) string {
	tags := make([]tag, len(roles))
	for i, r := range roles {
		tags[i] = tag{r.Name, "<@&" + r.ID + ">"}
	}
	return replaceTags(text, '@', tags)
}

// tagChannels turns each #channel-name into a clickable link to the channel.
func tagChannels(text string, channels []*discordgo.Channel) string {
	var tags []tag
	for _, c := range channels {
		if c.Type != discordgo.ChannelTypeGuildCategory {
			tags = append(tags, tag{c.Name, "<#" + c.ID + ">"})
		}
	}
	return replaceTags(text, '#', tags)
}

// replaceTags swaps each prefix+name (any letter case) for its mention.
func replaceTags(text string, prefix byte, tags []tag) string {
	// Longest name first, so "@Admin Senior" is not read as "@Admin".
	sort.SliceStable(tags, func(a, b int) bool { return len(tags[a].name) > len(tags[b].name) })

	match := func(rest string) *tag {
		for i := range tags {
			n := len(tags[i].name)
			if n == 0 || len(rest) < n || !strings.EqualFold(rest[:n], tags[i].name) {
				continue
			}
			// "#info-lama" must not become a link to #info.
			if next, _ := utf8.DecodeRuneInString(rest[n:]); !isWord(next) && !(prefix == '#' && next == '-') {
				return &tags[i]
			}
		}
		return nil
	}

	var sb strings.Builder
	for i := 0; i < len(text); {
		if text[i] == prefix {
			// A letter or slash before it means an address: admin@warga.id, https://x.id/#info.
			if prev, _ := utf8.DecodeLastRuneInString(text[:i]); !isWord(prev) && prev != '/' {
				if t := match(text[i+1:]); t != nil {
					sb.WriteString(t.mention)
					i += 1 + len(t.name)
					continue
				}
			}
		}
		sb.WriteByte(text[i])
		i++
	}
	return sb.String()
}

// BuildMessage errors are Indonesian sentences that are safe to show the admin.
// The image is only checked here; FetchImage attaches it when the message is sent.
func BuildMessage(title, body, imageURL string, roles []*discordgo.Role, channels []*discordgo.Channel) (*discordgo.MessageSend, error) {
	title, body, imageURL = strings.TrimSpace(title), strings.TrimSpace(body), strings.TrimSpace(imageURL)
	if title == "" {
		return nil, errors.New("Judul tidak boleh kosong.")
	}
	if body == "" {
		return nil, errors.New("Isi pesan tidak boleh kosong.")
	}
	content := tagChannels(tagRoles("# "+title+"\n"+body, roles), channels)
	if imageURL != "" && !strings.HasPrefix(imageURL, "https://") {
		return nil, errors.New("Link gambar harus diawali https://.")
	}
	if n := utf8.RuneCountInString(content); n > maxContent {
		return nil, fmt.Errorf("Pesan terlalu panjang: %d dari maksimal %d karakter (termasuk judul dan tag).", n, maxContent)
	}
	return &discordgo.MessageSend{
		Content: content,
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeRoles, discordgo.AllowedMentionTypeEveryone},
		},
	}, nil
}
