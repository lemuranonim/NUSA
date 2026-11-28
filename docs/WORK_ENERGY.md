# Kerja berulang dan energi — v0.5.2

Kontrak kerja ekonomi dapat diambil lagi setelah kontrak sebelumnya selesai, selama energi minimal 25, pemberi kerja NPC di domisili yang sama masih aktif, mempunyai dana upah dan kapasitas. Satu kontrak berlangsung lima menit nyata dan membayar 50 NUS. Tidak ada batas sekali per 24 jam. Satu aktivitas tenaga pribadi pada satu waktu tetap berlaku lintas pekerjaan, panen, belajar, kegiatan komunitas dan padat karya.

Energi dipotong 25 secara atomik saat kontrak dimulai. Pemulihan lima poin per menit dijeda selama interval kontrak ekonomi tersebut. Setelah waktu kontrak berakhir, pemulihan kembali normal. Aktivitas panen, belajar, tenaga komunitas dan padat karya mempertahankan aturan pemulihan sebelumnya. Dari 100 energi, empat kontrak langsung berturut-turut menggunakan 100 energi dan membayar total 200 NUS. Pada energi nol, lima menit istirahat memulihkan 25 energi untuk satu pekerjaan berikutnya.

Pemberi kerja membiayai upah di awal melalui escrow; uang tidak dicetak. Kontrak selesai dibayar sekali, memberi +12 XP/trade +1 melalui bukti payroll. Batas reputasi yang sudah ada tetap berlaku. Retry/idempotency dan permintaan dengan key berbeda tidak dapat memulai kontrak yang saling tumpang tindih. Penolakan karena energi, kesibukan, dana atau kapasitas menggulung balik seluruh transaksi.

Ruleset ekonomi lama `0.3.0-alpha.1` disimpan utuh dan hanya dapat diteruskan ke `0.5.2-work.1` setelah checksum cocok. Aktivasi dicatat sebagai event `RULESET_ACTIVATED`. Ruleset kehidupan `0.5.1-life.1` juga tetap utuh dan diteruskan ke `0.5.2-life.1`. Migration tambahan `007_repeatable_work.sql` menyimpan sisa waktu pemulihan dan waktu mulai aturan kerja baru; migration 001–006 tidak diubah. Tidak ada reset karakter, saldo, inventory, kontrak atau epoch.

Kontrak yang sudah dimulai sebelum aktivasi mempertahankan pemulihan energi sebelumnya. Kontrak baru menggunakan jeda pemulihan. Riwayat kontrak dan biaya aktivitas menjadi bukti interval tanpa pemulihan sehingga polling, keterlambatan worker, offline dan restart tidak mengembalikan energi yang semestinya terpakai. Sisa waktu kurang dari satu menit disimpan terpisah dari jam terakhir; jam mundur tidak memberi energi tambahan.

Beranda dan Ekonomi memakai aturan server yang sama, menunjukkan biaya energi, dan menonaktifkan tombol selama aktivitas berjalan atau energi kurang. Pilihan aturan ini tidak mengubah batas panen harian, upah, durasi kontrak, atau login lokal.

## Verifikasi — 1 November 2026

- TypeScript, production build, Go test dan vet lulus.
- **52 test PostgreSQL tingkat atas lulus**: world 7, ekonomi 16, governance 13, sosial 9, kehidupan 7. [Log lengkap](../artifacts/repeatable-work-integration-serial.log).
- Tes baru membuktikan empat kontrak berurutan menghabiskan 100 energi dan membayar 200 NUS/+48 XP; pekerjaan kelima ditolak, lalu diterima setelah lima menit istirahat. Dua belas permintaan dengan key berbeda hanya memulai satu kontrak per giliran.
- Tes upgrade mempertahankan kontrak berjalan, saldo dan ruleset lama; restart tidak menggeser waktu aktivasi. Polling pecahan menit, offline dan jam mundur tidak menggandakan pemulihan energi.
- Percobaan suite dengan paket paralel sempat melewati batas 40 koneksi cluster lokal. Runner kini memakai `-p 1` antar-paket; tes concurrency di dalam paket tetap berjalan penuh. Suite lengkap setelah penyesuaian lulus.
- Browser Beranda dan Ekonomi ID/EN menampilkan aturan yang sama dan tombol kerja aktif tanpa cooldown lama. Tidak ada error/warning aplikasi pada tab QA. [Bukti tampilan](../artifacts/nusa-repeatable-work.png).
- Database utama berhasil beralih ke dua ruleset baru; world ID/epoch, saldo karakter 686 NUS, jumlah kontrak dan total supply 10.000.000 NUS tetap sama. Selisih jurnal/saldo nol. Panen yang sudah berjalan sebelum restart diselesaikan worker dan menambah +15 XP/+1 agriculture secara normal; itu bukan reset atau hadiah migrasi. [Sebelum](../artifacts/work-before-upgrade.json) · [Sesudah](../artifacts/work-after-upgrade.json).

Server lokal tetap aktif. Pengujian ini tidak mengubah status kesiapan deployment publik.
