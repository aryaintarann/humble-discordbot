package bot

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/config"
	"humblebot/internal/store"
)

// ticketDiscord fakes the endpoints a ticket uses; the ticket holds 101 messages, so reading it takes two pages.
type ticketDiscord struct {
	flags   int
	failLog bool
	gone    bool // the ticket channel was deleted by hand
	calls   []string
	bodies  []string
}

func (f *ticketDiscord) RoundTrip(r *http.Request) (*http.Response, error) {
	path := r.URL.Path[strings.Index(r.URL.Path, "/v")+3:]
	code, out := 200, `{"id":"1"}`
	if r.Method != http.MethodGet {
		body := ""
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			body = string(b)
		}
		f.calls = append(f.calls, r.Method+" "+path)
		f.bodies = append(f.bodies, body)
	}
	switch {
	case strings.HasSuffix(path, "/applications/@me"):
		out = fmt.Sprintf(`{"id":"1","flags":%d}`, f.flags)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/guilds/g/channels"):
		out = `{"id":"50"}`
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/channels/log/messages") && f.failLog:
		code, out = 403, `{}`
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/channels/50"):
		if f.gone {
			code, out = 404, `{}`
		}
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/messages"):
		if r.URL.Query().Get("before") != "" {
			out = `[{"id":"1","content":"paling lama","author":{"id":"42","username":"budi"},"attachments":[{"id":"9","filename":"bukti.png"}]}]`
		} else {
			out = "[" + strings.TrimSuffix(strings.Repeat(`{"id":"2","content":"baru","author":{"id":"7","username":"staff"}},`, 100), ",") + "]"
		}
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func ticketBot(t *testing.T, f *ticketDiscord) *bot {
	t.Helper()
	s, err := discordgo.New("Bot x")
	if err != nil {
		t.Fatal(err)
	}
	s.Client = &http.Client{Transport: f}
	s.State.User = &discordgo.User{ID: "bot"}
	st, err := store.Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetTicketConfig(store.TicketConfig{StaffRoleID: "staff", CategoryID: "cat", LogChannelID: "log"}); err != nil {
		t.Fatal(err)
	}
	return &bot{s: s, cfg: config.Config{GuildID: "g", AdminRoleIDs: []string{"admin"}}, st: st}
}

func TestOpenTicketIsPrivateAndOnePerMember(t *testing.T) {
	f := &ticketDiscord{}
	b := ticketBot(t, f)
	u := &discordgo.User{ID: "42", Username: "budi"}
	for range 2 {
		if ch, err := b.openTicket(u); err != nil || ch != "50" {
			t.Fatal(ch, err)
		}
	}
	if len(f.calls) != 2 { // create + first message, only once
		t.Fatalf("calls: %v", f.calls)
	}
	for _, want := range []string{`{"id":"g","type":0,"deny":"1024","allow":"0"}`, `"id":"staff"`, `"id":"42"`, `"parent_id":"cat"`} {
		if !strings.Contains(f.bodies[0], want) {
			t.Errorf("missing %s in %s", want, f.bodies[0])
		}
	}
	f.gone = true
	if _, err := b.openTicket(u); err != nil || len(f.calls) != 4 {
		t.Fatalf("a hand-deleted ticket must not block a new one: %v %v", err, f.calls)
	}
}

func TestCanCloseTicket(t *testing.T) {
	b := ticketBot(t, &ticketDiscord{})
	if err := b.st.SetTicket("50", "42"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		channel, user, role string
		want                bool
	}{
		{"50", "42", "", true},
		{"50", "1", "staff", true},
		{"50", "1", "admin", true},
		{"50", "1", "other", false},
		{"60", "1", "admin", false}, // not a ticket: must never be deleted
	} {
		m := &discordgo.Member{User: &discordgo.User{ID: c.user}, Roles: []string{c.role}}
		if got := b.canCloseTicket(c.channel, m); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestCloseTicketKeepsChannelWithoutTranscript(t *testing.T) {
	for _, f := range []*ticketDiscord{{flags: 0}, {flags: 1 << 19, failLog: true}} {
		b := ticketBot(t, f)
		_ = b.st.SetTicket("50", "42")
		if err := b.closeTicket("50", &discordgo.User{ID: "7"}); err == nil {
			t.Fatal("want an error")
		}
		if strings.Contains(strings.Join(f.calls, ","), "DELETE") {
			t.Fatalf("calls: %v", f.calls)
		}
		if _, ok := b.st.TicketOwner("50"); !ok {
			t.Fatal("ticket must stay open")
		}
	}
}

func TestCloseTicketSendsWholeTranscriptThenDeletes(t *testing.T) {
	f := &ticketDiscord{flags: 1 << 19}
	b := ticketBot(t, f)
	_ = b.st.SetTicket("50", "42")
	if err := b.closeTicket("50", &discordgo.User{ID: "7"}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[0], "POST") || !strings.HasPrefix(f.calls[1], "DELETE") {
		t.Fatalf("calls: %v", f.calls)
	}
	old, recent := strings.Index(f.bodies[0], "budi (42): paling lama"), strings.Index(f.bodies[0], "staff (7): baru")
	if old < 0 || recent < old || !strings.Contains(f.bodies[0], "[file: bukti.png]") {
		t.Fatalf("transcript: %s", f.bodies[0])
	}
	if _, ok := b.st.TicketOwner("50"); ok {
		t.Fatal("ticket must be forgotten")
	}
}
