package bot

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/config"
	"humblebot/internal/store"
)

// fakeDiscord records writes and answers each send with the next message ID.
type fakeDiscord struct {
	mu       sync.Mutex
	nextID   int
	failSend bool
	calls    []string
	body     string
}

func (f *fakeDiscord) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	code, out := 200, `[{"id":"7","name":"Admin"}]`
	switch r.Method {
	case http.MethodPost:
		b, _ := io.ReadAll(r.Body)
		f.body = string(b)
		f.calls = append(f.calls, "send")
		out = fmt.Sprintf(`{"id":"%d"}`, f.nextID)
		if f.failSend {
			code, out = 403, `{}`
		}
	case http.MethodDelete:
		f.calls = append(f.calls, "delete "+r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		code, out = 204, ""
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func stickyBot(t *testing.T, f *fakeDiscord) *bot {
	t.Helper()
	s, err := discordgo.New("Bot x")
	if err != nil {
		t.Fatal(err)
	}
	s.Client = &http.Client{Transport: f}
	st, err := store.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSticky("c", store.Sticky{Title: "Aturan", Body: "Halo @Admin @everyone", MessageID: "100"}); err != nil {
		t.Fatal(err)
	}
	return &bot{s: s, cfg: config.Config{GuildID: "g"}, st: st}
}

func (b *bot) chat(channel, id string, flags discordgo.MessageFlags) {
	b.onMessage(b.s, &discordgo.MessageCreate{Message: &discordgo.Message{ID: id, ChannelID: channel, Flags: flags}})
}

func TestStickyBurstRepostsOnceWithoutPing(t *testing.T) {
	f := &fakeDiscord{nextID: 200}
	b := stickyBot(t, f)
	synctest.Test(t, func(t *testing.T) {
		b.chat("c", "101", 0)
		b.chat("c", "102", 0)
		b.chat("other", "103", 0)
		time.Sleep(2 * stickyDelay)
		b.chat("c", "200", 0) // the sticky's own event must not start a loop
		b.chat("c", "201", discordgo.MessageFlagsEphemeral)
		time.Sleep(2 * stickyDelay)
	})
	if got := strings.Join(f.calls, ","); got != "send,delete 100" {
		t.Fatalf("calls: %s", got)
	}
	if !strings.Contains(f.body, `"parse":[]`) || !strings.Contains(f.body, `"flags":4096`) || !strings.Contains(f.body, "7\\u003e") {
		t.Fatalf("body: %s", f.body)
	}
	if st, _ := b.st.Sticky("c"); st.MessageID != "200" {
		t.Fatalf("got %+v", st)
	}
}

func TestStickyFailedSendKeepsOld(t *testing.T) {
	f := &fakeDiscord{failSend: true}
	b := stickyBot(t, f)
	synctest.Test(t, func(t *testing.T) {
		b.chat("c", "101", 0)
		time.Sleep(2 * stickyDelay)
	})
	if got := strings.Join(f.calls, ","); got != "send" {
		t.Fatalf("calls: %s", got)
	}
	if st, _ := b.st.Sticky("c"); st.MessageID != "100" {
		t.Fatalf("got %+v", st)
	}
}

func TestStickyRemovedBeforeRepost(t *testing.T) {
	f := &fakeDiscord{}
	b := stickyBot(t, f)
	synctest.Test(t, func(t *testing.T) {
		b.chat("c", "101", 0)
		_ = b.st.DeleteSticky("c")
		time.Sleep(2 * stickyDelay)
	})
	if len(f.calls) != 0 {
		t.Fatalf("calls: %v", f.calls)
	}
}
