# Humble Roleplay Discord Bot: Design

Status: approved by the user on 2026-12-06.

## Intent

One small Discord bot on its own VPS (under 1 GB RAM). It shows the FiveM server's live status and is the official way for admins to post embeds to public channels.

## Goals

1. Bot profile shows a custom status such as `[87/128] on Humble Roleplay`, refreshed every 30-60 s. If the server does not respond: `Server offline`.
2. A permanent status embed, like txAdmin's `/status add`. `/status add` (admin only) creates one message that the bot edits every minute: status, players/slots, uptime if available, Connect button. The message ID is stored so it survives restarts.
3. Relay panel. One admin channel holds an embed with a "Kirim pengumuman" button. Flow: click, pick destination from a select menu, fill a form (title, body, colour, optional image), bot posts the embed to the destination channel. Destinations live in a config file.

## Non-goals

No txAdmin or game database link, no tickets, moderation or music. No Message Content Intent.

## Constraints

- Language and library: Go + discordgo (user's choice; lowest RAM, user wants to learn Go).
- Data source: `http://<IP>:50512/info.json` and `players.json`. Only counts are read; player identifiers are never stored or shown.
- Bot token lives only in `.env` on the VPS, never in git.
- Only configured admin roles may use the panel and `/status add`; the check runs in the bot, not only through button visibility.
- Disable every discordgo state cache that is not used.
- Bots can only set `name`, `state`, `type`, `url` on an activity, so the profile line uses a custom status (type 4). Buttons and images go in the status embed only.

## Approaches considered

| Option | Trade-off | Result |
|---|---|---|
| Go + discordgo | Lowest RAM (~15-30 MB estimated), more code | Chosen |
| Node.js + discord.js | Matches the project's JS, ~70-110 MB | Rejected: heavier |
| Python + discord.py | ~50-80 MB, adds another runtime | Rejected |

Relay trigger: a message prefix (needs Message Content Intent, reads every message, easy to mistype) was rejected in favour of a button + select + modal panel.

## Left to the builder

Go package layout, config file format, systemd unit, rate-limit and retry handling, how to verify in discordgo that modals and custom status (type 4) work as expected before relying on them.
