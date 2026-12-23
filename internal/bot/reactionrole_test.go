package bot

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestParseMessageLink(t *testing.T) {
	for link, want := range map[string]bool{
		"https://discord.com/channels/1/2/3":       true,
		" https://ptb.discord.com/channels/1/2/3 ": true,
		"https://discord.com/channels/9/2/3":       false, // another server
		"https://discord.com/channels/1/2":         false,
		"https://evil.com/channels/1/2/3":          false,
	} {
		ch, msg, ok := parseMessageLink(link, "1")
		if ok != want || ok && (ch != "2" || msg != "3") {
			t.Errorf("%q: got %q %q %v", link, ch, msg, ok)
		}
	}
}

func TestParseEmojiMatchesEvent(t *testing.T) {
	if api, key := parseEmoji("<a:pesta:55>"); api != "pesta:55" || key != emojiKey(discordgo.Emoji{ID: "55", Name: "ganti_nama"}) {
		t.Fatalf("got %q %q", api, key)
	}
	if api, key := parseEmoji("\u2764\uFE0F"); api != "\u2764\uFE0F" || key != emojiKey(discordgo.Emoji{Name: "\u2764"}) {
		t.Fatalf("got %q %q", api, key)
	}
}

func TestCheckReactionRole(t *testing.T) {
	roles := []*discordgo.Role{
		{ID: "g"},
		{ID: "event", Position: 1},
		{ID: "mod", Position: 2, Permissions: discordgo.PermissionKickMembers},
		{ID: "panel", Position: 3},
		{ID: "integrasi", Position: 4, Managed: true},
		{ID: "bot", Position: 5, Permissions: discordgo.PermissionManageRoles},
		{ID: "tinggi", Position: 6},
	}
	for id, want := range map[string]bool{"event": true, "g": false, "mod": false, "panel": false, "integrasi": false, "tinggi": false, "hilang": false} {
		if err := checkReactionRole(id, "g", roles, []string{"bot"}, []string{"panel"}); (err == nil) != want {
			t.Errorf("%s: %v", id, err)
		}
	}
	if checkReactionRole("event", "g", roles, []string{"tinggi"}, nil) == nil {
		t.Error("must require Manage Roles")
	}
}

type recordCalls []string

func (c *recordCalls) RoundTrip(r *http.Request) (*http.Response, error) {
	*c = append(*c, r.Method+" "+r.URL.Path[strings.Index(r.URL.Path, "/guilds"):])
	return &http.Response{StatusCode: 204, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

func TestReactionGivesAndTakesRole(t *testing.T) {
	b := stickyBot(t, nil)
	var calls recordCalls
	b.s.Client = &http.Client{Transport: &calls}
	b.s.State.User = &discordgo.User{ID: "bot"}
	if err := b.st.SetReactionRole("m", "🎉", "event"); err != nil {
		t.Fatal(err)
	}
	react := func(user, msg, emoji string) *discordgo.MessageReaction {
		return &discordgo.MessageReaction{UserID: user, MessageID: msg, Emoji: discordgo.Emoji{Name: emoji}}
	}
	b.onReactionAdd(b.s, &discordgo.MessageReactionAdd{MessageReaction: react("bot", "m", "🎉")})
	b.onReactionAdd(b.s, &discordgo.MessageReactionAdd{MessageReaction: react("u", "m", "👍")})
	b.onReactionAdd(b.s, &discordgo.MessageReactionAdd{MessageReaction: react("u", "lain", "🎉")})
	b.onReactionAdd(b.s, &discordgo.MessageReactionAdd{MessageReaction: react("u", "m", "🎉")})
	b.onReactionRemove(b.s, &discordgo.MessageReactionRemove{MessageReaction: react("u", "m", "🎉")})
	if got := strings.Join(calls, ","); got != "PUT /guilds/g/members/u/roles/event,DELETE /guilds/g/members/u/roles/event" {
		t.Fatalf("calls: %s", got)
	}
}

// panelDiscord answers the lookups addReactionRole makes; calls records only the writes.
type panelDiscord struct {
	failReact bool
	calls     []string
}

func (f *panelDiscord) RoundTrip(r *http.Request) (*http.Response, error) {
	code, out := 200, `{"id":"200","guild_id":"g","roles":["bot"]}`
	if r.Method != http.MethodGet {
		f.calls = append(f.calls, r.Method)
	}
	if strings.HasSuffix(r.URL.Path, "/roles") {
		out = `[{"id":"event","position":1},{"id":"mod","position":1,"permissions":"2"},{"id":"bot","position":2,"permissions":"268435456"}]`
	}
	if r.Method == http.MethodPut && f.failReact {
		code = 400
	}
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func TestAddReactionRolePostsNewMessage(t *testing.T) {
	for _, c := range []struct {
		role      string
		failReact bool
		want      string
	}{
		{"event", false, "POST,PUT"},
		{"event", true, "POST,PUT,DELETE"}, // no message is left behind without its emoji
		{"mod", false, ""},                 // refused before anything is posted
	} {
		b := stickyBot(t, nil)
		f := &panelDiscord{failReact: c.failReact}
		b.s.Client = &http.Client{Transport: f}
		b.s.State.User = &discordgo.User{ID: "bot"}
		_, err := b.addReactionRole("x", "", "Ambil role", "🎉", "🎉", c.role)
		if got := strings.Join(f.calls, ","); got != c.want || (err == nil) != (c.want == "POST,PUT") {
			t.Errorf("%+v: calls %q, err %v", c, got, err)
		}
		if _, ok := b.st.ReactionRole("200", "🎉"); ok != (err == nil) {
			t.Errorf("%+v: saved %v", c, ok)
		}
	}
}
