// Package relay validates admin input and builds the embed to post.
package relay

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

const defaultColour = 0x5865F2

var hexColour = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

const brandName = "Humble Roleplay"

// WithBrand adds the same logo + name as header (author) and footer.
func WithBrand(e *discordgo.MessageEmbed, logoURL string) {
	e.Author = &discordgo.MessageEmbedAuthor{Name: brandName, IconURL: logoURL}
	e.Footer = &discordgo.MessageEmbedFooter{Text: brandName, IconURL: logoURL}
}

// BuildEmbed errors are Indonesian sentences that are safe to show the admin.
func BuildEmbed(title, body, colourHex, imageURL string) (*discordgo.MessageEmbed, error) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if n := utf8.RuneCountInString(title); n < 1 || n > 256 {
		return nil, errors.New("Judul harus 1-256 karakter.")
	}
	if n := utf8.RuneCountInString(body); n < 1 || n > 4096 {
		return nil, errors.New("Isi pesan harus 1-4096 karakter.")
	}
	colour := defaultColour
	if c := strings.TrimSpace(colourHex); c != "" {
		if !hexColour.MatchString(c) {
			return nil, errors.New("Warna harus berformat #RRGGBB, contoh #FF0000.")
		}
		v, _ := strconv.ParseInt(c[1:], 16, 32)
		colour = int(v)
	}
	e := &discordgo.MessageEmbed{Title: title, Description: body, Color: colour}
	if u := strings.TrimSpace(imageURL); u != "" {
		if !strings.HasPrefix(u, "https://") {
			return nil, errors.New("Link gambar harus diawali https://.")
		}
		e.Image = &discordgo.MessageEmbedImage{URL: u}
	}
	return e, nil
}
