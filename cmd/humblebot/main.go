// Command humblebot runs the Humble Roleplay Discord bot.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"humblebot/internal/bot"
	"humblebot/internal/config"
	"humblebot/internal/store"
)

// loadDotEnv reads simple KEY=VALUE lines; real environment variables win.
func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		if line == "" || strings.HasPrefix(line, "#") || !ok {
			continue
		}
		if os.Getenv(strings.TrimSpace(k)) == "" {
			os.Setenv(strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
}

func main() {
	loadDotEnv(".env")
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("DISCORD_TOKEN is not set")
	}
	cfg, err := config.Load("config.json")
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Load("state.json")
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := bot.Run(ctx, token, cfg, st); err != nil {
		log.Fatal(err)
	}
}
