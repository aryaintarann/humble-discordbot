package relay

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/bwmarrin/discordgo"
)

const maxImage = 10 << 20 // Discord's upload limit for a server without boosts

// Discord shows an attachment as a picture only when its name has an image extension.
var imageExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// FetchImage downloads url so it can be sent as an attachment instead of a link.
// Its errors are safe to show the admin.
func FetchImage(hc *http.Client, url string) (*discordgo.File, error) {
	resp, err := hc.Get(strings.TrimSpace(url))
	if err != nil {
		return nil, fmt.Errorf("Gambar gagal diunduh: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Gambar gagal diunduh: server gambar menjawab %s.", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return nil, fmt.Errorf("Gambar gagal diunduh: %w", err)
	}
	if len(b) > maxImage {
		return nil, errors.New("Gambar terlalu besar, maksimal 10 MB.")
	}
	ct := http.DetectContentType(b)
	ext, ok := imageExt[ct]
	if !ok {
		return nil, errors.New("Link bukan file gambar (PNG, JPG, GIF, atau WebP). Pakai link langsung ke gambarnya.")
	}
	return &discordgo.File{Name: "gambar" + ext, ContentType: ct, Reader: bytes.NewReader(b)}, nil
}
