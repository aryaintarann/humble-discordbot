// Package auth decides who may use the admin features.
package auth

import "github.com/bwmarrin/discordgo"

func IsAdmin(m *discordgo.Member, adminRoleIDs []string) bool {
	if m == nil {
		return false
	}
	for _, have := range m.Roles {
		for _, want := range adminRoleIDs {
			if have == want {
				return true
			}
		}
	}
	return false
}
