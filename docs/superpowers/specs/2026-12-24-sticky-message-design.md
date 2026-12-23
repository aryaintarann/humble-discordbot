# Sticky message per channel

**Kenapa:** info penting (aturan, format) tidak tenggelam oleh chat.

**Hasil:** satu pesan per channel yang selalu paling bawah. Jumlah channel tidak dibatasi. Bisa tag role dan gambar.

**Pendekatan:**
1. Perintah `/sticky` di channel tujuan (dipilih): langkah paling sedikit, tanpa batas 25 menu Discord.
2. Tombol di panel: lebih banyak langkah dan daftar terbatas 25.
3. Cek berkala tiap menit: lebih sederhana, tetapi sticky telat turun.

**Aturan:**
- `/sticky set` membuka form judul, isi, tag role, gambar; terisi isi lama kalau sudah ada. `/sticky hapus` menghapusnya. Hanya role admin.
- Tag tampil tetapi tidak pernah mem-ping.
- Turun sekitar 5 detik setelah chat baru; chat beruntun memicu satu kiriman.
- Kirim yang baru dulu, baru hapus yang lama. Gagal kirim: yang lama tetap ada.
- Link gambar mati saat kirim ulang: dikirim tanpa gambar. Saat dipasang: ditolak.
- Tersimpan di `state.json`, tetap jalan setelah restart.
- Batas 2.000 karakter dan gambar 10 MB tetap berlaku.
- Intent baru: Guild Messages (tidak privileged); isi chat tidak dibaca.
