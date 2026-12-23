# Humble Roleplay Discord bot

Bot Discord ringan (Go) untuk Humble Roleplay:

- Bio bot: `[87/128] on Humble Roleplay`, atau `Server offline`.
- `/status add`: pesan status permanen yang di-edit tiap menit.
- `/panel`: panel tombol untuk admin mengirim pesan ke channel tujuan.

## 1. Buat bot di Discord

1. Buka https://discord.com/developers/applications, buat aplikasi baru, lalu tab **Bot**, salin token.
2. Tidak perlu mengaktifkan Privileged Intent apa pun.
3. Undang bot lewat OAuth2 URL Generator: scope `bot` dan `applications.commands`; izin **Send Messages**, **Embed Links**, **Attach Files** (untuk gambar), dan **Mention @everyone, @here, and All Roles** (supaya tag role benar-benar mem-ping).
4. Pastikan bot punya akses Send Messages di semua channel tujuan dan di channel status.

## 2. Jalankan dengan Docker (di VPS)

```
git clone <repo> && cd humble-bot
cp .env.example .env                  # isi DISCORD_TOKEN
mkdir data && cp config.example.json data/config.json   # isi server_url, guild_id, admin_role_ids
sudo chown -R 65532:65532 data        # container jalan sebagai non-root
chmod 600 .env
docker compose up -d --build
```

Log: `docker compose logs -f`. Update: `git pull && docker compose up -d --build`.
Ubah `data/config.json` lalu `docker compose restart`. `state.json` tersimpan di `data/`.

## 3. Dipakai

1. Jalankan `/panel` di channel admin, lalu `/status add` di channel status.
2. Admin klik **Kirim pengumuman**, pilih tujuan, isi form.
3. Tujuan dipilih langsung dari daftar channel Discord, tanpa setup di config.
   Tag role: pilih di menu **Tag role** (tag muncul di bawah isi), atau tulis `@NamaRole` di judul atau isi (nama persis, huruf besar/kecil bebas). `@everyone` dan `@here` juga mem-ping. Total pesan maksimal 2.000 karakter.
   Gambar: isi link https langsung ke file gambar (PNG, JPG, GIF, WebP, maks 10 MB). Bot mengunduhnya dan mengirimnya sebagai lampiran, jadi link harus tetap aktif selama template dipakai.
4. Template: klik **Kelola template** di panel untuk melihat daftar, **Tambah**, atau **Hapus** (nama yang sama menimpa). Saat kirim pengumuman, pilih template di menu bawah channel picker, form terisi otomatis dan bisa diedit. Kolom **Simpan sebagai template** di form kirim tetap bisa dipakai sebagai jalan pintas. Maksimal 25, tersimpan di `data/state.json`.

5. Notifikasi server: **Kelola template** lalu **Notifikasi server**, pilih template untuk server hidup dan mati. Pesan dikirim ke channel milik template. Role yang ditag di template kena ping setiap kali notifikasi terkirim.

Hanya role di `admin_role_ids` yang bisa memakai semua fitur di atas.

## Cek

```
docker compose ps
docker stats --no-stream humblebot-humblebot-1
```
