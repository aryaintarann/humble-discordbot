package bot

import (
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"

	"humblebot/internal/store"
)

func TestWelcomeTagsOnlyTheNewMember(t *testing.T) {
	f := &fakeDiscord{}
	b := stickyBot(t, f)
	join := func(guild string, u *discordgo.User) {
		b.onMemberAdd(b.s, &discordgo.GuildMemberAdd{Member: &discordgo.Member{GuildID: guild, User: u}})
	}
	join("g", &discordgo.User{ID: "42"}) // no welcome set yet
	// The fake answers both the role and the channel list with one item named Admin, ID 7.
	if err := b.st.SetWelcome(store.Welcome{ChannelID: "c", Title: "Halo", Body: "{user} baca #admin @everyone"}); err != nil {
		t.Fatal(err)
	}
	join("other", &discordgo.User{ID: "42"})
	join("g", &discordgo.User{ID: "43", Bot: true})
	if len(f.calls) != 0 {
		t.Fatalf("calls: %v", f.calls)
	}
	join("g", &discordgo.User{ID: "42"})
	if len(f.calls) != 1 {
		t.Fatalf("calls: %v", f.calls)
	}
	for _, want := range []string{`\u003c@42\u003e baca \u003c#7\u003e`, `"parse":[]`, `"users":["42"]`} {
		if !strings.Contains(f.body, want) {
			t.Errorf("missing %s in %s", want, f.body)
		}
	}
}
