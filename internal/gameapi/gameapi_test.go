package gameapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func server(info string, players int, code int, delay time.Duration) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		if code != 200 {
			w.WriteHeader(code)
			return
		}
		switch r.URL.Path {
		case "/info.json":
			w.Write([]byte(info))
		case "/players.json":
			list := make([]map[string]any, players)
			for i := range list {
				list[i] = map[string]any{"id": i}
			}
			json.NewEncoder(w).Encode(list)
		}
	}))
}

func TestFetchOnline(t *testing.T) {
	s := server(`{"vars":{"sv_maxClients":"128"}}`, 87, 200, 0)
	defer s.Close()
	got := Fetch(context.Background(), s.Client(), s.URL)
	want := Status{Online: true, Players: 87, MaxPlayers: 128}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestFetchServer500IsOffline(t *testing.T) {
	s := server("", 0, 500, 0)
	defer s.Close()
	if got := Fetch(context.Background(), s.Client(), s.URL); got.Online {
		t.Fatalf("want offline, got %+v", got)
	}
}

func TestFetchInvalidJSONIsOffline(t *testing.T) {
	s := server(`not json`, 3, 200, 0)
	defer s.Close()
	if got := Fetch(context.Background(), s.Client(), s.URL); got.Online {
		t.Fatalf("want offline, got %+v", got)
	}
}

func TestFetchTimeoutIsOffline(t *testing.T) {
	s := server(`{"vars":{"sv_maxClients":"128"}}`, 1, 200, 500*time.Millisecond)
	defer s.Close()
	c := &http.Client{Timeout: 200 * time.Millisecond}
	if got := Fetch(context.Background(), c, s.URL); got.Online {
		t.Fatalf("want offline, got %+v", got)
	}
}
