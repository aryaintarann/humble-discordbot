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

// tagRoles turns each @RoleName (any letter case) into a mention that pings the role.
func tagRoles(text string, roles []*discordgo.Role) string {
	// Longest name first, so "@Admin Senior" is not read as "@Admin".
	roles = append([]*discordgo.Role(nil), roles...)
	sort.SliceStable(roles, func(a, b int) bool { return len(roles[a].Name) > len(roles[b].Name) })

	match := func(rest string) *discordgo.Role {
		for _, r := range roles {
			n := len(r.Name)
			if n == 0 || len(rest) < n || !strings.EqualFold(rest[:n], r.Name) {
				continue
			}
			if next, _ := utf8.DecodeRuneInString(rest[n:]); !isWord(next) {
				return r
			}
		}
		return nil
	}

	var sb strings.Builder
	for i := 0; i < len(text); {
		if text[i] == '@' {
			// A letter before the @ means an address such as admin@warga.id.
			if prev, _ := utf8.DecodeLastRuneInString(text[:i]); !isWord(prev) {
				if r := match(text[i+1:]); r != nil {
					sb.WriteString("<@&" + r.ID + ">")
					i += 1 + len(r.Name)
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
func BuildMessage(title, body, imageURL string, roles []*discordgo.Role) (*discordgo.MessageSend, error) {
	title, body, imageURL = strings.TrimSpace(title), strings.TrimSpace(body), strings.TrimSpace(imageURL)
	if title == "" {
		return nil, errors.New("Judul tidak boleh kosong.")
	}
	if body == "" {
		return nil, errors.New("Isi pesan tidak boleh kosong.")
	}
	content := tagRoles("# "+title+"\n"+body, roles)
	var embeds []*discordgo.MessageEmbed
	if imageURL != "" {
		if !strings.HasPrefix(imageURL, "https://") {
			return nil, errors.New("Link gambar harus diawali https://.")
		}
		// An embed holding only the image shows the picture without its link in the text.
		embeds = []*discordgo.MessageEmbed{{Image: &discordgo.MessageEmbedImage{URL: imageURL}}}
	}
	if n := utf8.RuneCountInString(content); n > maxContent {
		return nil, fmt.Errorf("Pesan terlalu panjang: %d dari maksimal %d karakter (termasuk judul dan tag role).", n, maxContent)
	}
	return &discordgo.MessageSend{
		Content: content,
		Embeds:  embeds,
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeRoles, discordgo.AllowedMentionTypeEveryone},
		},
	}, nil
}
