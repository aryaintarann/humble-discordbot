package bot

import (
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/store"
)

const (
	modalStickyPre = "sticky_modal:"
	stickyDelay    = 5 * time.Second
)

// stickyChan is the in-memory state of one channel that has a sticky.
type stickyChan struct {
	send sync.Mutex // held while the sticky is replaced or removed

	mu      sync.Mutex // guards the fields below
	last    uint64     // newest message seen in the channel
	pending bool       // a repost is already scheduled
}

func (b *bot) stickyChan(channelID string) *stickyChan {
	c, _ := b.stickies.LoadOrStore(channelID, &stickyChan{})
	return c.(*stickyChan)
}

// onMessage schedules one repost per burst. The sticky's own message lands here too;
// repostSticky then finds it is already the newest and stops.
func (b *bot) onMessage(_ *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Flags&discordgo.MessageFlagsEphemeral != 0 {
		return
	}
	if _, ok := b.st.Sticky(m.ChannelID); !ok {
		return
	}
	id, _ := strconv.ParseUint(m.ID, 10, 64)
	c := b.stickyChan(m.ChannelID)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = max(c.last, id) // handlers run concurrently, so events can arrive out of order
	if !c.pending {
		c.pending = true
		time.AfterFunc(stickyDelay, func() { b.repostSticky(m.ChannelID) })
	}
}

func (b *bot) repostSticky(channelID string) {
	c := b.stickyChan(channelID)
	c.send.Lock()
	defer c.send.Unlock()
	c.mu.Lock()
	c.pending = false
	last := c.last
	c.mu.Unlock()

	t, ok := b.st.Sticky(channelID) // read under the lock: it may have been edited or removed meanwhile
	if !ok {
		return
	}
	if id, _ := strconv.ParseUint(t.MessageID, 10, 64); last <= id {
		return
	}
	m, err := b.buildSticky(t)
	if err == nil {
		// shortcut: the image is downloaded again on every repost, cache it if busy channels use big images
		if imgErr := attachImage(m, t.Image); imgErr != nil {
			log.Printf("sticky %s: %v", channelID, imgErr)
		}
		err = b.replaceSticky(channelID, t, m)
	}
	if err != nil {
		log.Printf("sticky %s: %v", channelID, err)
	}
}

// buildSticky shows role tags but never notifies anyone.
func (b *bot) buildSticky(t store.Sticky) (*discordgo.MessageSend, error) {
	m, err := b.buildMessage(t.Title, t.Body, t.Image)
	if err != nil {
		return nil, err
	}
	m.AllowedMentions = &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}
	m.Flags = discordgo.MessageFlagsSuppressNotifications
	return m, nil
}

// replaceSticky sends first and deletes after, so a failed send keeps the old copy.
// Caller holds the channel's send lock.
func (b *bot) replaceSticky(channelID string, t store.Sticky, m *discordgo.MessageSend) error {
	old, _ := b.st.Sticky(channelID)
	sent, err := b.s.ChannelMessageSendComplex(channelID, m)
	if err != nil {
		return err
	}
	t.MessageID = sent.ID
	err = b.st.SetSticky(channelID, t)
	if old.MessageID != "" {
		if delErr := b.s.ChannelMessageDelete(channelID, old.MessageID); delErr != nil && !isNotFound(delErr) {
			log.Printf("sticky %s: delete old: %v", channelID, delErr)
		}
	}
	return err
}

func (b *bot) onStickyCommand(s *discordgo.Session, i *discordgo.InteractionCreate, sub string) {
	switch sub {
	case "set":
		t, _ := b.st.Sticky(i.ChannelID)
		respondModal(s, i, modalStickyPre+i.ChannelID, "Sticky message",
			textField("title", "Judul", discordgo.TextInputShort, true, 256, t.Title),
			textField("body", "Isi pesan", discordgo.TextInputParagraph, true, 4000, t.Body),
			roleField(),
			textField("image", "Link gambar https (opsional)", discordgo.TextInputShort, false, 500, t.Image),
		)
	case "hapus":
		done := deferReply(s, i)
		c := b.stickyChan(i.ChannelID)
		c.send.Lock()
		defer c.send.Unlock()
		t, ok := b.st.Sticky(i.ChannelID)
		if !ok {
			done("Channel ini tidak punya sticky.")
			return
		}
		if err := b.st.DeleteSticky(i.ChannelID); err != nil {
			done("Gagal menyimpan: " + err.Error())
			return
		}
		if err := s.ChannelMessageDelete(i.ChannelID, t.MessageID); err != nil && !isNotFound(err) {
			done("Sticky dimatikan, tetapi pesannya gagal dihapus: " + err.Error())
			return
		}
		done("Sticky dihapus.")
	}
}

func (b *bot) onStickyModal(s *discordgo.Session, i *discordgo.InteractionCreate, dest string, v map[string]string) {
	if !b.allowedDest(dest) {
		ephemeral(s, i, "Tujuan tidak valid.")
		return
	}
	done := deferReply(s, i)
	t := store.Sticky{Title: v["title"], Body: v["body"], Image: v["image"]}
	m, err := b.buildSticky(t)
	if err == nil {
		err = attachImage(m, t.Image)
	}
	if err != nil {
		done(err.Error())
		return
	}
	c := b.stickyChan(dest)
	c.send.Lock()
	defer c.send.Unlock()
	if err := b.replaceSticky(dest, t, m); err != nil {
		done("Gagal memasang sticky (cek izin bot di channel ini): " + err.Error())
		return
	}
	done("Sticky terpasang di <#" + dest + ">.")
}
