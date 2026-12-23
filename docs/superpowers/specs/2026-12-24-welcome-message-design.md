# Welcome message

**Kenapa:** member baru disapa dan langsung diarahkan ke channel yang perlu dibaca.

**Pendekatan:**
1. Teks saja (dipilih): cukup dengan tag member dan tag channel.
2. Kartu gambar per member seperti Koya/MEE6: butuh library font, tidak diperlukan.

**Aturan:**
- `/welcome set` (form judul dan isi), `/welcome test` (contoh, hanya terlihat oleh admin), `/welcome hapus`. Hanya role admin.
- Satu welcome per server, di channel tempat `/welcome set` diketik.
- `{user}` menjadi tag member baru. `#nama-channel` dan `@NamaRole` bekerja seperti di pengumuman.
- Yang di-ping hanya member baru. Bot lain tidak disambut.
- Tersimpan di `state.json`. Member yang masuk saat bot mati tidak disambut.
- Intent baru: Server Members (privileged). Tanpa itu Discord menolak koneksi bot.

**Tidak dibuat:** gambar, pesan perpisahan, DM, role otomatis.
