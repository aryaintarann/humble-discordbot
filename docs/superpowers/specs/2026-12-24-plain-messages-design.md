# Pengumuman sebagai chat biasa

**Kenapa:** tag role di dalam embed tidak mem-ping siapa pun.

**Hasil:** pengumuman panel dan notifikasi server hidup/mati dikirim sebagai teks biasa (`# Judul`, isi, link gambar). `@NamaRole`, `@everyone`, dan `@here` mem-ping.

**Pendekatan:**
1. Bot mengubah `@NamaRole` jadi tag asli (dipilih): bebas posisi, jalan di template, tetapi nama harus persis.
2. Menu pilih role sebelum form: tidak bisa salah ketik, tetapi langkah bertambah dan posisi tag tetap.
3. Admin menulis `<@&ID>`: kode paling sedikit, tetapi merepotkan admin.

**Aturan:** maksimal 2.000 karakter setelah tag diubah. Warna, logo, dan `logo_url` dihapus; nilai lama di file diabaikan. Pesan status dan panel admin tetap embed.
