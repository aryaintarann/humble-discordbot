# Tiket

**Kenapa:** member bisa minta bantuan secara privat, dan staff punya arsip percakapannya.

**Pendekatan:**
1. Channel privat per tiket (dipilih): sama seperti Ticket Tool, izin per orang jelas.
2. Thread privat: tidak memakan kuota channel, tetapi staff harus ditambahkan satu per satu.

**Aturan:**
- `/tiket pasang` (role staff, kategori, channel log) memasang panel di channel itu. Hanya role admin. Menjalankannya lagi mengganti pengaturan.
- Semua member bisa klik **Buat tiket**. Satu tiket terbuka per member.
- Tiket dilihat oleh pembuatnya, role staff, dan bot. Pembuat, staff, dan admin bisa menutupnya, dengan konfirmasi.
- Saat ditutup, transcript `.txt` dikirim ke channel log, lalu channel dihapus. Kalau transcript gagal, channel tidak dihapus.
- Transcript hanya teks dan nama file. File dan gambar ikut terhapus.
- Tersimpan di `state.json`.
- Butuh izin Manage Channels dan Message Content Intent (privileged, cukup diaktifkan di Developer Portal).

**Tidak dibuat:** claim, form, beberapa jenis tiket, reopen, tambah user.
