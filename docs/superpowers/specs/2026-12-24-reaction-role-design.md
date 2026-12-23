# Reaction role

**Kenapa:** member mengambil role sendiri (misalnya notifikasi event) tanpa menunggu admin.

**Pendekatan:**
1. Perintah yang ditempel ke pesan yang sudah ada (dipilih): berlaku untuk pengumuman panel maupun pesan admin.
2. Form khusus yang membuat pesan baru: lebih banyak langkah, pesan lama tidak bisa dipakai.

**Aturan:**
- `/reactionrole tambah` (teks pesan baru atau link pesan, emote, role) dan `/reactionrole hapus` (link pesan, emote). Hanya role admin.
- Klik reaction memberi role, mencabut reaction mencabut role.
- Emote yang sama di pesan yang sama mengganti role. Maksimal 20 emote per pesan (batas Discord).
- Ditolak: role berizin admin atau moderasi, role di `admin_role_ids`, role integrasi, role di atas bot, dan pesan sticky.
- Menghapus pasangan tidak mencabut role yang sudah dimiliki.
- Tersimpan di `state.json`. Reaction saat bot mati tidak diproses.
- Intent baru: Guild Message Reactions (tidak privileged).

**Tidak dibuat:** batas satu role per pesan, daftar pasangan.
