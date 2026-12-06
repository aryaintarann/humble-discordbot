# Humble Roleplay Discord Bot Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go Discord bot that shows live FiveM status (bot profile line + permanent status embed) and lets admins post embeds to chosen channels through a button/select/form panel.

**Architecture:** One long-running process. A poller reads `info.json` and `players.json` from the game server and feeds two consumers: the profile status and the status-embed editor. Admin interactions (slash command, panel button, select menu, modal) are handled by discordgo interaction handlers. Pure logic (status parsing, text and embed building, permission check, state storage) lives in small packages with unit tests; discordgo calls stay thin.

**Tech Stack:** Go 1.22+, `github.com/bwmarrin/discordgo`, stdlib only otherwise (`net/http`, `encoding/json`, `httptest`).

**Spec:** `docs/superpowers/specs/2026-12-06-humble-bot-design.md`

## Global Constraints

- Language/library: Go + discordgo. No other runtime dependencies.
- Data source: `http://<IP>:50512/info.json` and `/players.json`; only counts are read. Player identifiers are never stored, logged or shown.
- Token only in `.env` (`DISCORD_TOKEN`) on the VPS; `.env` and `state.json` are in `.gitignore`. No secrets in git.
- Only roles listed in `config.json` `admin_role_ids` may use the panel and `/status add`; checked in the handler.
- No Message Content Intent. Intents: `IntentsGuilds` only.
- Disable unused discordgo caches (`TrackMembers`, `TrackPresences`, `TrackVoice`, `TrackEmojis`, `TrackThreads`, `TrackThreadMembers`, `TrackStickers` false; `MaxMessageCount` 0).
- Profile line format: `[87/128] on Humble Roleplay`; offline: `Server offline`. Refresh every 30-60 s (config, default 45 s).
- Status embed edited every 60 s; message ID persisted across restarts.
- Interactions must be answered within 3 s.
- Bots can only set `name`, `state`, `type`, `url` on an activity: use a custom status (type 4); buttons only on the status embed.

## Review Focus

- Game server returns HTTP 500, invalid JSON, or hangs: result is offline within the HTTP timeout, bot keeps running.
- Status message was deleted by a human: next tick recreates it and stores the new ID.
- Bot restarts: status embed keeps being edited, no duplicate message.
- Colour hex invalid or image URL not `https`: form is rejected with a clear message to the admin, nothing is posted.
- Non-admin presses the panel button or runs `/status add`: ephemeral denial, no modal, no post.
- Destination channel where the bot lacks permission: admin gets an ephemeral error, not a silent failure.

---

## File structure

```
go.mod
cmd/humblebot/main.go           wiring only
internal/config/config.go       Config, Load
internal/gameapi/gameapi.go     Status, Fetch
internal/presence/presence.go   Line
internal/store/store.go         Store (state.json)
internal/statusembed/embed.go   Build
internal/relay/embed.go         BuildEmbed (validation)
internal/auth/auth.go           IsAdmin
internal/bot/bot.go             discordgo session, poll loop, interaction handlers
deploy/humblebot.service        systemd unit
config.example.json, .env.example, .gitignore, README.md
```

### Task 1: Project scaffold, config and game API client

**Files:**
- Create: `go.mod`, `.gitignore`, `.env.example`, `config.example.json`, `internal/config/config.go`, `internal/gameapi/gameapi.go`
- Test: `internal/config/config_test.go`, `internal/gameapi/gameapi_test.go`

**Interfaces:**
- Produces:
  - `type Config struct { ServerURL, ConnectURL, GuildID, PanelChannelID string; AdminRoleIDs []string; Destinations []Destination; PollSeconds int }`
  - `type Destination struct { Label, ChannelID string }`
  - `func Load(path string) (Config, error)` (defaults `PollSeconds` to 45; errors if `ServerURL`, `GuildID` empty or `Destinations` empty)
  - `type Status struct { Online bool; Players, MaxPlayers int }`
  - `func Fetch(ctx context.Context, c *http.Client, baseURL string) Status` (never returns an error: any failure gives `Status{}` with `Online` false)

- [ ] **Step 1: Write failing tests.** `TestLoadDefaultsPoll` (missing `poll_seconds` gives 45), `TestLoadRejectsEmptyDestinations`; `TestFetchOnline` (httptest serving `{"vars":{"sv_maxClients":"128"}}` and a 87-element players array gives `{true,87,128}`), `TestFetchServer500IsOffline`, `TestFetchInvalidJSONIsOffline`, `TestFetchTimeoutIsOffline` (handler sleeps past a 200 ms client timeout).
- [ ] **Step 2: Run** `go test ./...` Expected: FAIL (packages undefined).
- [ ] **Step 3: Implement** both packages with the signatures above. `Fetch` calls both endpoints, caps response body with `io.LimitReader` (1 MiB), decodes only `vars.sv_maxClients` and the array length. JSON keys in `config.json`: `server_url`, `connect_url`, `guild_id`, `panel_channel_id`, `admin_role_ids`, `destinations[{label,channel_id}]`, `poll_seconds`.
- [ ] **Step 4: Verify against the live server.** Run `curl http://<IP>:50512/info.json` and confirm `vars.sv_maxClients` exists; if the key differs, fix `Fetch` and its test fixture.
- [ ] **Step 5: Run** `go test ./...` Expected: PASS.
- [ ] **Step 6: Commit** `git init` (if needed) then `git commit -m "feat: config and game status client"`.

### Task 2: Presence text and permanent status embed

**Files:**
- Create: `internal/presence/presence.go`, `internal/statusembed/embed.go`, `internal/store/store.go`
- Test: `internal/presence/presence_test.go`, `internal/statusembed/embed_test.go`, `internal/store/store_test.go`

**Interfaces:**
- Consumes: `gameapi.Status`
- Produces:
  - `func presence.Line(s gameapi.Status) string`
  - `func statusembed.Build(s gameapi.Status, connectURL string, now time.Time) (*discordgo.MessageEmbed, []discordgo.MessageComponent)` (green embed when online, red when offline; components hold one link button "Connect" pointing to `connectURL`)
  - `type store.Store struct{...}`; `func store.Load(path string) (*Store, error)` (missing file gives empty store); `func (s *Store) StatusMessage() (channelID, messageID string)`; `func (s *Store) SetStatusMessage(channelID, messageID string) error` (atomic write: temp file then rename)

- [ ] **Step 1: Write failing tests.** `TestLineOnline` expects `[87/128] on Humble Roleplay`; `TestLineOffline` expects `Server offline`; `TestBuildOnlineColourAndFields` (green, fields STATUS and PLAYERS `87/128`); `TestBuildOfflineColour` (red); `TestBuildHasConnectButton`; `TestStoreRoundTrip` (set, reload from disk, same IDs); `TestStoreMissingFileIsEmpty`.
- [ ] **Step 2: Run** `go test ./internal/...` Expected: FAIL.
- [ ] **Step 3: Implement** the three packages. Embed title is `Humble Roleplay`; colours `0x2ECC71` and `0xE74C3C`.
- [ ] **Step 4: Run** `go test ./internal/...` Expected: PASS.
- [ ] **Step 5: Commit** `feat: presence line, status embed, state store`.

### Task 3: Relay embed validation and admin check

**Files:**
- Create: `internal/relay/embed.go`, `internal/auth/auth.go`
- Test: `internal/relay/embed_test.go`, `internal/auth/auth_test.go`

**Interfaces:**
- Produces:
  - `func relay.BuildEmbed(title, body, colourHex, imageURL string) (*discordgo.MessageEmbed, error)` (title 1-256 chars, body 1-4096; empty colour gives `0x5865F2`; colour must match `#RRGGBB`; image optional but must start with `https://`; errors are Indonesian sentences safe to show the admin)
  - `func auth.IsAdmin(m *discordgo.Member, adminRoleIDs []string) bool` (nil member is false)

- [ ] **Step 1: Write failing tests.** `TestBuildEmbedValid`, `TestBuildEmbedDefaultColour`, `TestBuildEmbedBadColour`, `TestBuildEmbedHTTPImageRejected`, `TestBuildEmbedEmptyTitleRejected`, `TestBuildEmbedBodyTooLong`, `TestIsAdminMatchingRole`, `TestIsAdminNoRole`, `TestIsAdminNilMember`.
- [ ] **Step 2: Run** `go test ./internal/...` Expected: FAIL.
- [ ] **Step 3: Implement** both packages.
- [ ] **Step 4: Run** `go test ./internal/...` Expected: PASS.
- [ ] **Step 5: Commit** `feat: relay embed validation and admin check`.

### Task 4: Bot wiring (poll loop, status, panel, relay)

**Files:**
- Create: `internal/bot/bot.go`, `cmd/humblebot/main.go`
- Test: `internal/bot/bot_test.go` (only the pure helper `destinationFromCustomID`)

**Interfaces:**
- Consumes: everything from Tasks 1-3.
- Produces: `func bot.Run(ctx context.Context, token string, cfg config.Config, st *store.Store) error`; helper `func destinationFromCustomID(id string) (channelID string, ok bool)` for the modal custom ID `relay_modal:<channelID>`.

- [ ] **Step 1: Write failing test** `TestDestinationFromCustomID` (valid ID gives channel ID; wrong prefix or empty channel gives `ok` false).
- [ ] **Step 2: Run** `go test ./internal/bot/` Expected: FAIL.
- [ ] **Step 3: Implement `bot.Run`.** Session with `IntentsGuilds` and the cache settings from Global Constraints. Register guild commands `/status` (subcommand `add`) and `/panel` (admin posts the panel embed with button `relay_open` in `PanelChannelID`). Handlers, all checking `auth.IsAdmin` first and replying ephemerally on denial:
  - `/status add`: post `statusembed.Build` in the current channel, save IDs with `SetStatusMessage`.
  - Button `relay_open`: ephemeral reply with a string select of `cfg.Destinations`.
  - Select: respond with `InteractionResponseModal` (custom ID `relay_modal:<channelID>`, text inputs: title, body (paragraph), colour, image URL; the last two optional).
  - Modal submit: `relay.BuildEmbed`, send to channel, ephemeral confirmation or the error text (including Discord permission errors).
  - Poll loop (ticker every `PollSeconds`, 60 s for the embed): `gameapi.Fetch`, then `UpdateStatusComplex` with an activity of type custom (`ActivityTypeCustom`) and `State: presence.Line(s)`; edit the stored status message, and if edit returns 404 recreate it in the stored channel and save the new ID.
  Confirm in the pinned discordgo version that `ActivityTypeCustom` exists and that the profile shows the line; if not, use the numeric type 4.
- [ ] **Step 4: Implement `main.go`.** Read `DISCORD_TOKEN` from the environment (load `.env` if present, simple `KEY=VALUE` parse), `config.Load("config.json")`, `store.Load("state.json")`, run with a context cancelled on SIGINT/SIGTERM.
- [ ] **Step 5: Run** `go vet ./... && go test ./...` Expected: PASS.
- [ ] **Step 6: Manual verification in a test Discord server.** Check: profile line shows `[x/y] on Humble Roleplay`; stopping the game server turns it into `Server offline` within one poll; `/status add` posts and keeps editing; deleting that message gets it recreated; restart keeps editing the same message; panel flow posts to the chosen channel; a non-admin is refused; bad colour/http image shows an error and posts nothing.
- [ ] **Step 7: Commit** `feat: bot wiring`.

### Task 5: Deployment files

**Files:**
- Create: `deploy/humblebot.service`, `README.md`

- [ ] **Step 1: Write the systemd unit** (`User=humblebot`, `WorkingDirectory=/opt/humblebot`, `ExecStart=/opt/humblebot/humblebot`, `EnvironmentFile=/opt/humblebot/.env`, `Restart=always`, `MemoryMax=128M`).
- [ ] **Step 2: Write README** covering: create the bot in the Developer Portal, invite scopes (`bot`, `applications.commands`) and permissions (Send Messages, Embed Links), build with `GOOS=linux GOARCH=amd64 go build -o humblebot ./cmd/humblebot`, copy files to the VPS, fill `.env` and `config.json`, enable the service.
- [ ] **Step 3: Verify** `systemctl status humblebot` shows active on the VPS and RAM is under 50 MB (`ps -o rss`).
- [ ] **Step 4: Commit** `docs: deployment files`.
