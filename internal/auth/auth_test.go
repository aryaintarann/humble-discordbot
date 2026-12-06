package auth

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestIsAdminMatchingRole(t *testing.T) {
	m := &discordgo.Member{Roles: []string{"1", "2"}}
	if !IsAdmin(m, []string{"9", "2"}) {
		t.Fatal("want admin")
	}
}

func TestIsAdminNoRole(t *testing.T) {
	if IsAdmin(&discordgo.Member{Roles: []string{"1"}}, []string{"2"}) {
		t.Fatal("want not admin")
	}
}

func TestIsAdminNilMember(t *testing.T) {
	if IsAdmin(nil, []string{"2"}) {
		t.Fatal("nil member must not be admin")
	}
}

func TestIsAdminEmptyAdminList(t *testing.T) {
	if IsAdmin(&discordgo.Member{Roles: []string{"1"}}, nil) {
		t.Fatal("empty admin list must deny everyone")
	}
}
