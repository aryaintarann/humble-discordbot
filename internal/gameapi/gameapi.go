// Package gameapi reads player counts from the FiveM server's public endpoints.
package gameapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type Status struct {
	Online     bool
	Players    int
	MaxPlayers int
}

const maxBody = 1 << 20

func get(ctx context.Context, c *http.Client, url string, v any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v) == nil
}

// Fetch never returns an error: any failure means the server is offline.
func Fetch(ctx context.Context, c *http.Client, baseURL string) Status {
	base := strings.TrimRight(baseURL, "/")
	var info struct {
		Vars struct {
			MaxClients string `json:"sv_maxClients"`
		} `json:"vars"`
	}
	if !get(ctx, c, base+"/info.json", &info) {
		return Status{}
	}
	var players []json.RawMessage // only the count is used, identifiers are never read
	if !get(ctx, c, base+"/players.json", &players) {
		return Status{}
	}
	max, _ := strconv.Atoi(info.Vars.MaxClients)
	return Status{Online: true, Players: len(players), MaxPlayers: max}
}
