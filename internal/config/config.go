// Package config loads the bot's non-secret settings from config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

type Destination struct {
	Label     string `json:"label"`
	ChannelID string `json:"channel_id"`
}

type Config struct {
	ServerURL      string        `json:"server_url"`
	ConnectURL     string        `json:"connect_url"`
	GuildID        string        `json:"guild_id"`
	PanelChannelID string        `json:"panel_channel_id"`
	AdminRoleIDs   []string      `json:"admin_role_ids"`
	Destinations   []Destination `json:"destinations"`
	PollSeconds    int           `json:"poll_seconds"`
}

func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("parse %s: %w", path, err)
	}
	if c.ServerURL == "" || c.GuildID == "" {
		return c, errors.New("config: server_url and guild_id are required")
	}
	if len(c.Destinations) == 0 {
		return c, errors.New("config: at least one destination is required")
	}
	if len(c.Destinations) > 25 {
		return c, errors.New("config: at most 25 destinations (Discord select menu limit)")
	}
	if c.PollSeconds <= 0 {
		c.PollSeconds = 45
	}
	return c, nil
}
