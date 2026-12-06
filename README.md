# Humble Roleplay Discord bot

Bot Discord ringan (Go) untuk Humble Roleplay:

- Bio bot: `[87/128] on Humble Roleplay`, atau `Server offline`.
- `/status add`: pesan status permanen yang di-edit tiap menit.
- `/panel`: panel tombol untuk admin mengirim embed ke channel tujuan.

## 1. Buat bot di Discord

1. Buka https://discord.com/developers/applications, buat aplikasi baru, lalu tab **Bot**, salin token.
2. Tidak perlu mengaktifkan Privileged Intent apa pun.
3. Undang bot lewat OAuth2 URL Generator: scope `bot` dan `applications.commands`; izin **Send Messages** dan **Embed Links**.
4. Pastikan bot punya akses Send Messages di semua channel tujuan dan di channel status.

## 2. Build

```
GOOS=linux GOARCH=amd64 go build -o humblebot ./cmd/humblebot
```

## 3. Pasang di VPS

```
sudo useradd -r -s /usr/sbin/nologin humblebot
sudo mkdir -p /opt/humblebot && sudo chown humblebot: /opt/humblebot
# salin humblebot, config.json, .env ke /opt/humblebot
cp .env.example .env            # isi DISCORD_TOKEN
cp config.example.json config.json   # isi server_url, guild_id, admin_role_ids, destinations
sudo chmod 600 /opt/humblebot/.env
sudo cp deploy/humblebot.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now humblebot
```

`.env` dan `state.json` jangan pernah masuk git (sudah ada di `.gitignore`).

## 4. Dipakai

1. Jalankan `/panel` di channel admin, lalu `/status add` di channel status.
2. Admin klik **Kirim pengumuman**, pilih tujuan, isi form.
3. Tujuan baru: tambah ke `destinations` di `config.json` (maksimal 25), lalu restart service.

Hanya role di `admin_role_ids` yang bisa memakai semua fitur di atas.

## Cek

```
systemctl status humblebot
ps -o rss= -C humblebot    # RAM dalam KB
```
