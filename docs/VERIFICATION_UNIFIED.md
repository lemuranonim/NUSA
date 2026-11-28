# Verifikasi integrasi NUSA v0.5.1

31 Oktober 2026, workspace `D:\NUSA`, PostgreSQL 18, Go portabel 1.27.3 dan Next.js 16.4.3. Scope: [satu alur permainan](UNIFIED_PLAY.md).

## Hasil

| Pemeriksaan                   | Hasil                                                                             |
| ----------------------------- | --------------------------------------------------------------------------------- |
| TypeScript / production build | Lulus; beranda, karakter, dunia, ekonomi, komunitas, governance dan alias demo    |
| Go unit test dan vet          | Lulus                                                                             |
| PostgreSQL world              | 7 test tingkat atas lulus                                                         |
| PostgreSQL economy            | 15 test tingkat atas lulus                                                        |
| PostgreSQL governance         | 13 test tingkat atas lulus                                                        |
| PostgreSQL social             | 9 test tingkat atas lulus                                                         |
| PostgreSQL life               | 4 test tingkat atas lulus                                                         |
| Total integrasi               | **48 test PostgreSQL tingkat atas**                                               |
| Browser                       | Navigasi ID/EN, desktop dan tampilan responsif ponsel, lintas modul dan sesi lama |
| Restart saat job berjalan     | Snapshot karakter dan job identik; job kemudian selesai satu kali                 |

[Log integrasi lengkap](../artifacts/unified-integration-tests.log) · [Uji kehidupan terfokus](../artifacts/unified-life-tests.log). Database test `nusa_test_*` dibuat terisolasi dan dibersihkan. Tidak ada reset world utama atau pengubahan migration 001–005. `006_unified_life.sql` diterapkan setelah lolos test terisolasi; setelah diterapkan ke world utama, file tersebut dipertahankan immutable.

## Skenario integrasi baru

- **Panen → inventory → pasar:** 100 retry concurrent dengan key sama membuat satu job, satu cost energi dan konsumsi tiga WATER. Worker memberi output serta XP sekali. Hasil yang sama dijual melalui order book kepada pemain fixture lain; saldo dan inventory tetap cocok dengan ledger/movement.
- **Belajar:** biaya 30 NUS memakai journal; +20 XP dan dua poin keahlian baru setelah 120 detik. Menjalankan worker lagi tidak menggandakan reward. Service Initialize ulang tidak menghapus progres.
- **Level lintas modul:** read model governance membaca level XP yang sama dengan halaman karakter; eligibility pemerintahan memakai sumber level tersebut, dengan aturan minimum level tetap dari governance.
- **Tidak ada aktivitas tenaga ganda:** belajar/panen tidak dapat dimulai saat kontrak kerja berjalan; pekerjaan tidak dapat dimulai saat tenaga komunitas berjalan. Payroll yang selesai memberi XP sekali; kegiatan bersama memberi XP hanya setelah sukses dan bukti labor terverifikasi.
- **Rollback:** kekurangan energi tidak menyimpan job, biaya energi parsial atau tuition. Seluruh fixture memeriksa supply 10.000.000 NUS, journal seimbang, saldo sesuai ledger dan inventory sesuai movement.
- **Pengalaman lama:** signature cookie yang salah ditolak. Pengaitan sah mempertahankan nilai XP/skill tanpa menggandakan uang. Retry idempotent, dan karakter lain tidak dapat mengklaim ulang legacy ID yang sudah terhubung.
- **Boundary HTTP:** tanpa sesi 401, tanpa CSRF 403, parameter reward client `xp=999` ditolak 400. Read model memakai sesi yang sama dengan ekonomi/governance/community.

Suite lama tetap mencakup replay tick, pemulihan worker, 100 pembeli/transfer/ballot, procurement, source reputasi, scope organisasi, konflik kepentingan, privasi ballot/DM dan pencabutan SSE.

## Bukti pada world utama

World ID `93432424-0ecb-586c-85d8-eb0efe22fa50`, seed 20261031 dan epoch `2026-10-30T22:50:25Z` tetap sama. Tick tidak dipercepat atau direset. Phase menjadi `NUSA_ALPHA`; seluruh modul memakai backend yang sama di port 8081. Port 8080 tidak lagi dijalankan launcher. Link `/demo` terverifikasi masuk ke `/`; `/api/*` lama dipensiunkan dengan respons 410.

Profil Arga Pratama, jabatan BPD, usaha, organisasi, pesan dan inventory v0.5 tetap terbaca. Dengan cookie demo Arga yang sah, tombol pengaitan membawa **29 XP**, agriculture 2, trade 2, civic 1 ke aktor utama. Dompet tetap **855 NUS**, tanpa kredit uang/barang/jabatan dari prototipe.

Kemudian melalui UI:

1. Sesi belajar agriculture mengurangi dompet menjadi **825 NUS** dan energi menjadi 90. Halaman ekonomi langsung menunjukkan 825 NUS yang sama. Setelah dua menit nyata, XP menjadi **49**, agriculture **4**; energi pulih menurut server.
2. Panen pribadi memulai satu job 180 detik, energi berkurang menjadi 80, estimasi output tiga GRAIN tersimpan. Backend direstart saat status masih running. [Sebelum](../artifacts/unified-before-restart.json) dan [sesudah](../artifacts/unified-after-restart.json) identik, tanpa memasukkan energi/server time yang memang terus bergerak.
3. Worker kemudian menyelesaikan job menjadi **tiga GRAIN** di inventory pribadi Sumberjati, XP **64**, agriculture **5**. Dompet tetap 825 NUS. Sesi belajar dan panen masing-masing tercatat sekali; tidak ada reward ulang saat restart. [Snapshot karakter akhir](../artifacts/unified-final-character.json).
4. Tautan **Panen → pasar** membuka `/economy?commodity=GRAIN#market` dengan GRAIN dipilih. Inventory pribadi dan gudang usaha tetap memakai akun ekonomi yang benar, bukan salinan saldo UI.
5. Wilayah kunjungan Mekarjaya bertahan dari ekonomi ke atlas; bahasa Inggris bertahan ke governance dan komunitas. Domisili Arga tetap Sumberjati. Feed Mekarjaya dapat dibaca; composer pengunjung dinonaktifkan dengan penjelasan. Mengembalikan kunjungan Sumberjati membuka ruang domisili yang benar.
6. Navigasi organisasi dan notifikasi membuka tab yang dituju. Koperasi lama tetap pendaftaran 1/3, kas nol; integrasi UI tidak memberikan permission finansial atau pemerintahan tambahan.

[Inspeksi publik akhir](../artifacts/unified-public-inspection.json) mencatat supply **10.000.000 NUS**, **0** journal tidak seimbang, **0** mismatch saldo, **0** mismatch inventory dan **0** outbox tertunda. Save legacy tetap disimpan; saldo/barang/proyek/ballot prototipe tidak diimpor karena aturan lama berbeda.

## UI dan perbaikan hasil QA

Satu sidebar dan context bar digunakan pada semua route. Bahasa, karakter, dompet, energi dan region tidak kembali ke default ketika berpindah fitur. Aktivitas persisten mempunyai penanda progres lintas halaman. Pending request memakai key yang sama dan terikat pada aktor. Bootstrap client menunggu preferensi bahasa sebelum merender halaman agar reload ID/EN tidak menimbulkan hydration mismatch.

QA menemukan audit governance yang memiliki payload JSON null. Akses template dibuat nullable agar catatan tersebut tetap dapat ditampilkan. Setelah perbaikan, jalur governance, ekonomi, komunitas dan beranda yang diuji tidak menghasilkan error/warning aplikasi. Tautan ke section dipulihkan setelah data async tersedia; native anchor yang sudah tersedia tetap berfungsi. Jeda kontrak kerja lama dibaca oleh beranda, sehingga integrasi tidak mereset kesempatan kerja harian.

Pemeriksaan visual memakai desktop 1280 dan emulasi responsif 390; sidebar ponsel mempertahankan label aksesibel. Ini pemeriksaan browser lokal, bukan uji perangkat fisik atau audit aksesibilitas menyeluruh.

![Beranda terpadu](../artifacts/nusa-unified-desktop.jpg)

[Ponsel ID](../artifacts/nusa-unified-mobile.jpg) · [Ponsel EN](../artifacts/nusa-unified-mobile-en.jpg) · [Pemerintahan dalam layout bersama](../artifacts/nusa-unified-governance.jpg).

Server QA production dihentikan setelah pemeriksaan. Server pengembangan yang sebelumnya digunakan pengguna dijalankan kembali dengan launcher tunggal; hasil terbaru aktif pada `http://127.0.0.1:3000/`, tanpa memerlukan restart backend manual. Proses/log lokal dicatat pada `artifacts/nusa-development-process.json` dan log development terkait. Cluster PostgreSQL yang sudah berjalan tetap dipertahankan.

Tetap **alpha lokal**, tanpa hosting publik atau autentikasi produksi baru. Batas domain v0.5 dan pekerjaan operasional di [UNIFIED_PLAY.md](UNIFIED_PLAY.md) tetap berlaku.
