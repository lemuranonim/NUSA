# Verifikasi Social & Community Alpha v0.5

Tanggal: 31 Oktober 2026. Workspace `D:\NUSA`; PostgreSQL 18 proyek port 55432; Go portabel 1.27.3; Next.js 16.4.3. Scope dan batas: [SOCIAL_V0.5.md](SOCIAL_V0.5.md).

## Pemeriksaan akhir

| Pemeriksaan | Hasil |
|---|---|
| `npm run typecheck` | Lulus |
| `npm run build` | Lulus; `/community` dihasilkan bersama dunia, ekonomi dan governance |
| `npm run test:api` | Lulus; test database dilewati tanpa env test |
| `node scripts/go.mjs vet ./...` | Lulus |
| PostgreSQL world | 7 test tingkat atas lulus |
| PostgreSQL economy | 15 test tingkat atas lulus |
| PostgreSQL governance | 13 test tingkat atas lulus |
| PostgreSQL social | 9 test tingkat atas lulus, ditambah test model smoothing |
| Browser | Desktop 1280, ponsel 390, antarmuka ID/EN; tidak ada overflow horizontal |
| Restart backend v0.5 | Snapshot profil, domisili, dompet, reputasi, organisasi, kegiatan dan pesan identik |

Total **44 test integrasi PostgreSQL tingkat atas** dalam [log final](../artifacts/v05-integration-tests.log). Suite memakai database `nusa_test_*` terisolasi dan membersihkannya setelah selesai. World utama tidak direset. Build awal dan regresi final memakai source v0.5; perubahan terakhir sesudah build web hanya pada backend, test dan dokumentasi, tanpa perubahan UI.

Saat pemeriksaan terakhir, satu test tambahan sempat gagal kompilasi karena deklarasi ulang variabel pada test immutability pesan. Deklarasinya diperbaiki; regresi lengkap berikutnya dan final lulus. Pemeriksaan catch-up juga memperbaiki urutan ingest reputasi menjadi waktu penyelesaian agar backlog memakai cap yang sama dengan worker online.

## Skenario blueprint

| Skenario | Bukti |
|---|---|
| SOC-001 follow tanpa duplikasi | `RelationshipsBlocksAndPrivacy` |
| SOC-002 satu permintaan pertemanan aktif | Retry lima kali; ID sama; aktor selain target tidak dapat menerima |
| SOC-003 block | Send/read DM ditolak setelah block |
| SOC-004 satu domisili aktif dan riwayat | `ResidencyAndNeighborhoodScope`; cache aktor dan riwayat governance ikut berubah |
| SOC-005 RT sesuai domisili | RT wilayah lain ditolak; akses RT lama hilang setelah pindah |
| SOC-006 syarat aktivasi organisasi | Tiga karakter nyata fixture; status aktif setelah persetujuan anggota ketiga |
| SOC-007 transaksi tanpa mandat | Bendahara/anggota tidak dapat mengeksekusi mandate tidak sah; proposer tidak dapat membayar sendiri |
| SOC-008 kontribusi retry | 100 request concurrent dengan key sama menghasilkan satu kontribusi dan satu transfer |
| SOC-009 reward event sekali | Dua tenaga selesai; run worker berulang tidak mengubah reward/journal lagi |
| SOC-010 cap interaksi pasangan | Tiga kontrak dengan employer sama, semua tertinggal saat worker offline, hanya +2 Economic Reliability |
| SOC-011 private organization chat | Aktor nonanggota ditolak |
| SOC-012 pencabutan saat online | Koneksi HTTP SSE nyata menerima `access.revoked` setelah anggota dikeluarkan |
| SOC-013 DM moderator | Tidak dapat membaca DM; review ditolak tanpa `review_private`; kasus laporan sah dengan izin khusus diaudit |
| SOC-014 tick offline | Empat tick terpadu menghasilkan 16 baris history sosial tanpa pemain online |
| SOC-015 rollback kontribusi | Fault setelah ledger mengembalikan seluruh transaksi; saldo/journal tidak bocor |
| SOC-016 source event dedup | Worker/reward diulang; source dan applied score tetap satu kali |
| SOC-017 teks asli terjemahan | Terjemahan penulis dibaca tanpa mengubah original; update langsung original ditolak trigger |
| SOC-018 organisasi bukan pemerintah | Mandat meneruskan proposal biasa; anggota tidak memperoleh authority kepala; vendor anggota terkena COI |

Tambahan: uang dan barang gotong royong mempunyai journal/movement nyata, dikonsumsi setelah target terpenuhi, pelayanan publik bertambah sekali; kegiatan gagal mengembalikan dana; koperasi memakai order book nyata dan shipment sampai delivered; domisili baru mencabut keanggotaan/ruang organisasi lokal lama; suspended citizen tidak dapat membaca treasury melalui service maupun HTTP. Anonymous mendapat 401 dan mutasi tanpa CSRF mendapat 403. Endpoint reputasi menyertakan scores serta sumber bukti.

Test pemulihan membuka pool PostgreSQL baru dan service baru, menjalankan Initialize lagi, lalu membandingkan pesan tersimpan. Setiap fixture memeriksa ledger seimbang, saldo sesuai ledger, inventory sesuai movement, reserved sesuai reservation, dan total supply tetap 10.000.000 NUS. Regresi lama mencakup world replay 120 tick, 100 pembeli/transfer/ballot, public procurement, confidentiality dan election continuity.

## Bukti world lokal

World tetap `93432424-0ecb-586c-85d8-eb0efe22fa50`, seed 20261031 dan epoch `2026-10-30T22:50:25Z`. Phase menjadi `SOCIAL_ALPHA`, tick berlanjut ke 2. Total NPC tetap 10.100; cohort Sumberjati 2.500. Migration `005_social.sql` sudah diterapkan tanpa menimpa migration 001–004.

Arga Pratama, usaha dan jabatan BPD lama tetap terbaca. Domisili RT 001/RW 001 Sumberjati; UI menolak pindah selama jabatan aktif. Dompet 855 NUS pada snapshot. Reputasi 53 Civic, 51 Economic, 50 Trust, dengan sumber proyek publik terverifikasi dan kontrak payroll. Tidak ada mint atau reward dari follow, organisasi baru maupun registrasi kegiatan.

Melalui browser lokal:

- Satu pesan berlabel **Uji v0.5** diposting ke RT dan tetap terbaca setelah navigasi/reload/restart backend.
- Terjemahan Inggris disimpan sebagai terjemahan penulis; UI Inggris tetap menunjukkan pesan Indonesia asli dan label sumber terjemahan.
- **Koperasi Tani Sumberjati** dibentuk sebagai organisasi alpha dengan satu anggota. Status tetap pendaftaran 1/3, kas nol; deposit dan mandat transaksi belum dibuka. Tidak dibuat anggota NPC/akun palsu untuk memaksa aktivasi.
- **Uji Pertemuan Warga RT 001** dijadwalkan, Arga mendaftar. Setelah deadline nyata, kegiatan gagal karena tidak memenuhi dua kontributor/target tenaga. Tidak ada dana/barang yang disetor atau reward diberikan pada percobaan ini. Jalur sukses lengkap diuji pada database terisolasi.
- Pergantian RT → ruang organisasi kosong → RT tidak membawa pesan ruang lama. Permintaan pertemanan warga lain yang sudah ada dibiarkan tanpa tindakan.

[Inspeksi agregat](../artifacts/v05-public-inspection.json): supply **10.000.000 NUS**, **0** journal tidak seimbang, **0** selisih saldo, **0** selisih inventory, **0** outbox tertunda. Belanja publik kumulatif 4.975 NUS; komitmen nol. Proyek pasar v0.4 sudah selesai melalui worker dan waktu nyata, tanpa mempercepat jam world.

Backend terbaru dibangun sebagai binary QA dan dijalankan dua kali pada port 8082, memakai cluster/world yang sama. Server pengembangan pengguna pada port 3000/8080/8081 tetap berjalan. [Snapshot sebelum](../artifacts/social-before-restart.json) dan [sesudah](../artifacts/social-after-restart.json) identik byte demi byte; SHA-256 keduanya `76CF9AED11BA19F96A1F27540FBAAE5ED29DA289F243B5E2BEEDDE783E4A2524`. Snapshot sengaja tidak memasukkan server time. Restart QA tidak mengganti cookie atau profil aktif.

## Bukti tampilan dan batas verifikasi

![Dashboard desktop](../artifacts/nusa-v05-desktop.jpg)

[Ponsel](../artifacts/nusa-v05-mobile.jpg) · [Inggris dan terjemahan penulis](../artifacts/nusa-v05-desktop-en.jpg) · [Detail koperasi](../artifacts/nusa-v05-organizations.jpg).

Browser tidak mencatat warning/error aplikasi selama pemeriksaan. UI memakai data API, form sesuai eligibility, label aksesibel, original UGC, status koneksi dan status kegiatan aktual. Pemeriksaan ini tidak menggantikan audit aksesibilitas menyeluruh atau benchmark 50–100 pemain.

QA lokal tidak menguji Supabase Auth/Broadcast produksi, provider terjemahan mesin, operator provisioning, sanksi/appeal reputasi atau pembubaran organisasi. Batas tersebut dijelaskan dalam [spesifikasi alpha](SOCIAL_V0.5.md). Tidak ada deployment publik. Proses backend QA dihentikan setelah pemeriksaan; server pengembangan yang sudah berjalan dibiarkan aktif. Go tidak hot reload: restart `npm run dev` untuk memuat perubahan backend terakhir pada server pengembangan tersebut.
