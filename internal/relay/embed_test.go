package relay

import (
	"strings"
	"testing"
)

func TestBuildEmbedValid(t *testing.T) {
	e, err := BuildEmbed("Judul", "Isi", "#FF0000", "https://x.test/a.png")
	if err != nil {
		t.Fatal(err)
	}
	if e.Title != "Judul" || e.Description != "Isi" || e.Color != 0xFF0000 || e.Image == nil || e.Image.URL != "https://x.test/a.png" {
		t.Fatalf("unexpected embed %+v", e)
	}
}

func TestBuildEmbedDefaultColour(t *testing.T) {
	e, err := BuildEmbed("J", "I", "", "")
	if err != nil || e.Color != 0x5865F2 || e.Image != nil {
		t.Fatalf("err=%v embed=%+v", err, e)
	}
}

func TestBuildEmbedBadColour(t *testing.T) {
	for _, c := range []string{"red", "#FFF", "#GGGGGG", "FF0000"} {
		if _, err := BuildEmbed("J", "I", c, ""); err == nil {
			t.Fatalf("colour %q should be rejected", c)
		}
	}
}

func TestBuildEmbedHTTPImageRejected(t *testing.T) {
	if _, err := BuildEmbed("J", "I", "", "http://x.test/a.png"); err == nil {
		t.Fatal("http image should be rejected")
	}
}

func TestBuildEmbedEmptyTitleRejected(t *testing.T) {
	if _, err := BuildEmbed("  ", "I", "", ""); err == nil {
		t.Fatal("empty title should be rejected")
	}
}

func TestBuildEmbedBodyTooLong(t *testing.T) {
	if _, err := BuildEmbed("J", strings.Repeat("a", 4097), "", ""); err == nil {
		t.Fatal("4097-char body should be rejected")
	}
}

func TestBuildEmbedTitleTooLong(t *testing.T) {
	if _, err := BuildEmbed(strings.Repeat("a", 257), "I", "", ""); err == nil {
		t.Fatal("257-char title should be rejected")
	}
}

func TestWithBrandHeaderAndFooterMatch(t *testing.T) {
	e, _ := BuildEmbed("J", "I", "", "")
	WithBrand(e, "https://x.test/l.png")
	if e.Author.Name != "Humble Roleplay" || e.Footer.Text != e.Author.Name || e.Footer.IconURL != e.Author.IconURL || e.Author.IconURL == "" {
		t.Fatalf("author=%+v footer=%+v", e.Author, e.Footer)
	}
}
