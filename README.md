# Humble Roleplay Discord bot

Bot Discord ringan (Go) untuk Humble Roleplay:

- Bio bot: `[87/128] on Humble Roleplay`, atau `Server offline`.
- `/status add`: pesan status permanen yang di-edit tiap menit.
- `/panel`: panel tombol untuk admin mengirim pesan ke channel tujuan.
- `/sticky set`: pesan yang selalu berada paling bawah di sebuah channel.
- `/reactionrole tambah`: member mendapat role dengan klik emote di sebuah pesan.
- `/welcome set`: sambutan otomatis untuk member baru.
- `/tiket pasang`: panel tombol untuk member membuat tiket bantuan privat.

## 1. Buat bot di Discord

1. Buka https://discord.com/developers/applications, buat aplikasi baru, lalu tab **Bot**, salin token.
2. Di tab **Bot**, aktifkan **Server Members Intent** (untuk welcome). Wajib: tanpa ini Discord menolak koneksi dan seluruh bot tidak jalan (`4014: Disallowed intent(s)` di log). Untuk tiket, aktifkan juga **Message Content Intent**: tanpa ini transcript kosong, jadi panel tiket ditolak.
3. Undang bot lewat OAuth2 URL Generator: scope `bot` dan `applications.commands`; izin **View Channels**, **Send Messages**, **Embed Links**, **Attach Files** (untuk gambar), **Manage Roles**, **Manage Channels** (untuk tiket), **Add Reactions**, **Read Message History** (untuk reaction role), dan **Mention @everyone, @here, and All Roles** (supaya tag role benar-benar mem-ping).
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
   Tag channel: tulis `#nama-channel` di judul atau isi (nama persis, termasuk emoji). Berlaku juga di template dan sticky.
   Gambar: isi link https langsung ke file gambar (PNG, JPG, GIF, WebP, maks 10 MB). Bot mengunduhnya dan mengirimnya sebagai lampiran, jadi link harus tetap aktif selama template dipakai.
4. Template: klik **Kelola template** di panel untuk melihat daftar, **Tambah**, atau **Hapus** (nama yang sama menimpa). Saat kirim pengumuman, pilih template di menu bawah channel picker, form terisi otomatis dan bisa diedit. Kolom **Simpan sebagai template** di form kirim tetap bisa dipakai sebagai jalan pintas. Maksimal 25, tersimpan di `data/state.json`.

5. Notifikasi server: **Kelola template** lalu **Notifikasi server**, pilih template untuk server hidup dan mati. Pesan dikirim ke channel milik template. Role yang ditag di template kena ping setiap kali notifikasi terkirim.

6. Sticky: ketik `/sticky set` di channel tujuan, lalu isi form. Ketik lagi untuk mengedit, `/sticky hapus` untuk menghapus. Satu sticky per channel, jumlah channel tidak dibatasi. Sticky turun sekitar 5 detik setelah ada chat baru. Tag role tampil tetapi tidak mem-ping. Link gambar harus tetap aktif: kalau mati, sticky berikutnya terkirim tanpa gambar.

7. Reaction role: ketik `/reactionrole tambah`, lalu isi pesan, emote, dan role. Kolom pesan diisi teks (bot mengirimnya sebagai pesan baru di channel itu) atau link pesan yang sudah ada (klik kanan pesan, **Copy Message Link**). Untuk emote lain di pesan yang sama, ulangi dengan link pesannya (maks 20 per pesan). Klik emote memberi role, mencabutnya melepas role. `/reactionrole hapus` melepas emote, role yang sudah dimiliki member tetap ada. Posisi role bot harus di atas role yang dibagikan (Server Settings > Roles). Role admin atau moderasi dan pesan sticky ditolak. Reaction saat bot mati tidak diproses, jadi member perlu mengulanginya.

8. Welcome: ketik `/welcome set` di channel sambutan, lalu isi form. Tulis `{user}` untuk tag member baru dan `#nama-channel` untuk tag channel. `/welcome test` menampilkan contoh yang hanya terlihat olehmu, `/welcome hapus` mematikannya. Hanya ada satu welcome: `/welcome set` di channel lain memindahkannya. Hanya member baru yang kena ping. Member yang masuk saat bot mati tidak disambut.

9. Tiket: ketik `/tiket pasang` di channel panel, lalu pilih role staff, kategori, dan channel log. Member klik **Buat tiket** dan mendapat channel yang hanya terlihat olehnya dan staff (satu tiket terbuka per member). Pembuat, staff, atau admin klik **Tutup tiket**: transcript teks dikirim ke channel log, lalu channel dihapus. File dan gambar tidak ikut tersimpan, jadi simpan dulu bukti penting. Buat channel log khusus staff. Ketik `/tiket pasang` lagi untuk mengganti pengaturan, lalu hapus panel lama.

Hanya role di `admin_role_ids` yang bisa memakai semua fitur di atas, kecuali tombol tiket.

## Cek

```
docker compose ps
docker stats --no-stream humblebot-humblebot-1
```
