# Project NUSA — Master Architecture v0.6

[Stabilisasi v0.6.1](docs/STABILIZATION_V0.6.1.md) sedang berjalan: optimasi proxy frontend sudah aktif, backup game berhasil diuji restore lokal, dan template email NUSA siap. Kandidat pengurangan lock pembacaan backend sudah lulus regresi dan belum diterapkan ke Cloud Run. Seluruh gate GDD belum selesai; karakter dan progres dunia tetap dipertahankan.

Satu karakter, dompet, inventory dan progres untuk beraktivitas, bekerja, berdagang, berorganisasi dan bermusyawarah. Beranda menyatukan aktivitas harian, energi, XP, keahlian, status pekerjaan, serta tautan lanjutan ke dunia, ekonomi, komunitas dan pemerintahan. Bahasa dan wilayah kunjungan mengikuti pemain di seluruh halaman.

Panduan pemain: [Indonesia](docs/PLAYER_GUIDE_ID.md) · [English](docs/PLAYER_GUIDE_EN.md). Halaman `/id/guide` dan `/en/guide` memuat alur awal, NUS/energi, pasar/usaha, komunitas/proyek, serta bantuan saat aktivitas belum bisa dilanjutkan. Salinan teks dan halaman memakai sumber konten yang sama; perbarui dengan `node scripts/write-player-guide.mjs`.

Implementasi **alpha lokal dan staging online** Go + PostgreSQL + Next.js. [Main di staging](https://nusa-staging.vercel.app/id) · [Status dan gate GDD v0.6](docs/GDD_V0.6_STATUS.md) · [Master Architecture v0.6](docs/MASTER_ARCHITECTURE_V0.6.md) · [Verifikasi v0.6](docs/VERIFICATION_V0.6.md) · [Panduan integrasi](docs/UNIFIED_PLAY.md). Acuan domain: [sosial](docs/SOCIAL_V0.5.md), [governance](docs/GOVERNANCE_V0.4.md), [ekonomi](docs/ECONOMY_V0.3.md).

v0.6 memindahkan actor ke `core.actors`, menambahkan akun/karakter terpisah, verifikasi JWT Supabase, API envelope/request ID, antrean dengan lease dan outbox kanonis. API dan worker mempunyai executable terpisah untuk deployment; launcher lokal tetap satu perintah. `/id` dan `/en` mempertahankan satu layout/progres; `/account` menyediakan alur akun saat provider dikonfigurasi. Tidak ada reset atau perubahan aturan kerja v0.5.2.

Staging memakai Supabase Auth/PostgreSQL, frontend Vercel dan API Cloud Run privat melalui WIF. Worker HTTP privat dijalankan Cloud Scheduler setiap menit. Login nyata, karakter hosted dan alur tiga akun uji sudah berjalan; [bukti E2E per tahap](docs/HOSTED_E2E_EXECUTION_V0.6.md) mencatat hasil dan deadline asli. Private Broadcast tetap nonaktif dan pembaruan memakai polling. Dunia/save lokal terpisah dari dunia online; akun online yang sama mengambil karakter online yang sama, bukan save browser lokal. [Penyiapan akun Supabase](docs/SUPABASE_AUTH_SETUP.md) · [Penyiapan staging](docs/STAGING_SETUP_V0.6.md).

Seluruh GDD dan gate rilis belum selesai. Target performa hosted belum tercapai; pengiriman email/recovery nyata, Broadcast, simulasi lanjutan, operasi/moderasi dan load/soak representatif masih terbuka. GitHub CI tersedia sebagai source, belum dipush/diaktifkan pada pekerjaan ini. Optimasi query/pembacaan energi sudah deployed pada API `00003-rqm`, dengan batas akses dan audit lulus; P95 dashboard/ekonomi membaik tetapi masih di atas500ms. [Hasil rollout](docs/STAGING_READ_MODEL_REVIEW_V0.6.md) · [Performa](docs/HOSTED_PERFORMANCE_FINDINGS_V0.6.md) · [Runbook operasi](docs/runbooks/OPERATIONS_V0.6.md).

Pembaruan v0.5.2 mengaktifkan kerja berulang dengan energi sebagai batas dan pemulihan dijeda selama kontrak. [Aturan dan verifikasi 52 test PostgreSQL](docs/WORK_ENERGY.md).

## Jalankan

```powershell
cd D:\NUSA
npm run dev
```

| Halaman                                          | Fungsi                                                                 |
| ------------------------------------------------ | ---------------------------------------------------------------------- |
| [Beranda](http://127.0.0.1:3000/)                | Aktivitas harian dan kelanjutan progres lintas fitur                   |
| [Karakter](http://127.0.0.1:3000/character)      | Energi, XP, keahlian, reputasi, inventory dan jejak kontribusi         |
| [Komunitas](http://127.0.0.1:3000/community)     | RT/RW, feed, relasi, organisasi, kas/mandat, kegiatan dan reputasi     |
| [Pemerintahan](http://127.0.0.1:3000/governance) | Jabatan, pemilu, musyawarah, anggaran, proyek, kebijakan dan audit     |
| [Ekonomi](http://127.0.0.1:3000/economy)         | Profil lokal, pekerjaan, usaha, produksi, pasar, pengiriman dan proyek |
| [Dunia](http://127.0.0.1:3000/world)             | Sembilan wilayah, empat permukiman dan 10.100 NPC                      |
| [Tautan lama /demo](http://127.0.0.1:3000/demo)  | Dialihkan ke beranda terpadu; tidak menjalankan dunia kedua            |

URL bahasa: [Indonesia](http://127.0.0.1:3000/id) · [English](http://127.0.0.1:3000/en) · [Akun](http://127.0.0.1:3000/id/account).

Memerlukan Node.js 22+, Go 1.25+, dan executable PostgreSQL 15+. Workspace ini sudah mempunyai Go portabel di `.tools/go` dan PostgreSQL 18 pada `C:/Program Files/PostgreSQL/18/bin`. Untuk checkout baru, jalankan `npm install` terlebih dahulu.

Launcher membangun **satu backend** Go di `127.0.0.1:8081` untuk dunia, kehidupan karakter, ekonomi, governance dan komunitas; Next.js berjalan di `127.0.0.1:3000`. Tanpa `WORLD_DATABASE_URL`, launcher memakai cluster khusus proyek pada port **55432**, database `nusa_world`, dengan data/konfigurasi di `.data/foundation-postgres`. Layanan/database PostgreSQL lain tidak diubah.

Ctrl+C menghentikan aplikasi serta cluster yang dimulai launcher. Cluster yang sudah berjalan sebelumnya dibiarkan berjalan. Perintah manual: `npm run db:start` / `npm run db:stop`. Preview build: `npm run build`, lalu `npm run preview`.

## Kehidupan dan milestone yang terhubung

Lapisan kehidupan menggunakan migration `006_unified_life.sql` dan tambahan `007_repeatable_work.sql`: energi pulih lima poin/menit di luar kontrak kerja ekonomi, panen pribadi tiga menit dengan biaya air wilayah, dan belajar dua menit dengan tuition 30 NUS melalui ledger. Kontrak kerja dapat diulang setelah selesai tanpa jeda 24 jam, dengan biaya 25 energi, durasi lima menit dan upah 50 NUS. Pekerjaan ekonomi, padat karya dan tenaga komunitas memakai energi/progres yang sama. XP/keahlian hanya diberikan setelah bukti penyelesaian. Seluruh aktivitas memakai waktu nyata; satu aktivitas tenaga pribadi berjalan pada satu waktu. [Aturan kerja dan energi](docs/WORK_ENERGY.md).

Save v0.1 tetap tersimpan sebagai arsip. Cookie demo yang sah dapat menghubungkan XP/keahlian sekali ke karakter utama; saldo, barang, jabatan dan ballot prototipe tidak disalin karena aturan/supply berbeda. Backend demo tidak lagi dimulai launcher dan API lamanya mengembalikan 410. Lihat [kebijakan kesinambungan](docs/UNIFIED_PLAY.md).

## Milestone yang terhubung

| Milestone                      | Implementasi alpha                                                                                       |
| ------------------------------ | -------------------------------------------------------------------------------------------------------- |
| E01 Monetary Foundation        | Akun terpisah, double-entry ledger append-only, bootstrap 10 juta NUS, starter dari reserve, idempotency |
| E02 Commodity & Inventory      | Lima komoditas, available/reserved/transit, reservation per order/job, audit movement dan WAC            |
| E03 Work & Production          | Lima resep, kapasitas/labor terbatas, reservasi bahan/upah, job persisten, payroll/cancellation          |
| E04 Regional Marketplace       | Limit/IOC, price-time priority, resting price, partial fill, refund dan biaya pasar ke treasury          |
| E05 NPC Economy                | Empat household aggregate, 20 produsen, input/pangan, produksi/upah/konsumsi enam jam dan welfare        |
| E06 Logistics & Public Finance | Dua belas rute, shipment persisten, tarif tersimpan, budget/escrow, pengadaan dan konstruksi jalan       |
| E07 Balancing & Administration | CPI/stale reference, inspector, histori/hash, metrik, modifier internal, outbox ke feed lokal dan tes    |

Pemerintahan v0.4 aktif melalui G01–G07: office/authority, musyawarah, anggaran berversi, proyek/kebijakan, pemilu hibrida, continuity dan inspector/tests. Pemilu awal hanya Sumberjati. Desa lain memakai kepala NPC; Puspasari memakai lurah yang ditunjuk. Warga yang memenuhi syarat dapat mengambil kursi BPD alpha dan mencalonkan diri sebagai kepala desa. Proyek v0.3 yang sudah berjalan tetap diselesaikan; usulan baru mengikuti prosedur v0.4.

Sosial v0.5 menghubungkan S01–S07 sebagai alpha: profil dan satu domisili aktif, follow/friend/professional/block, feed RT/RW/wilayah serta ruang anggota/DM, organisasi minimal tiga warga, kas terpisah dan mandat anggota, lima template kegiatan, reputasi dari bukti server, empat indikator sosial dan integrasi governance. Organisasi tidak memberikan kewenangan pemerintah. Riwayat tersimpan di PostgreSQL; pembaruan lokal memakai SSE dengan pengecekan izin ulang. Terjemahan opsional disediakan penulis; penyedia terjemahan otomatis dan Supabase Broadcast belum dihubungkan.

## Persistensi dan waktu

Migration `002_economy.sql` menambahkan schema `economy` ke database P0. Aktivasi mempertahankan world ID, seed, epoch, kalender, dan save demo lama. Bootstrap uang/barang dilakukan tepat sekali dan diaudit. Ruleset ekonomi `0.3.0-alpha.1` disimpan dengan checksum; isi versi yang sudah dipakai tidak ditimpa.

Migration `003_governance.sql` menambahkan schema `governance` dan `governance_private`. Aktivasi mengimpor kewajiban proyek lama dan mempertahankan saldo, stock, bisnis serta kalender. Ruleset pemerintahan `0.4.0-alpha.1` memakai pendaftaran/kampanye/voting 5/5/5 menit dan pengesahan 1 menit; masa jabatan tetap 90 hari nyata. Aturan alpha ditampilkan di dashboard. Tidak ada reset atau bootstrap uang tambahan.

Migration `005_social.sql` menambahkan schema `social`, 24 unit RT/RW, akun organisasi/kegiatan, bukti kontribusi dan scope usulan organisasi. Ruleset `0.5.0-alpha.1`: aktivasi tiga anggota; mandat pengurus 90 hari; voting dua menit; mandat transaksi kedaluwarsa 24 jam; tenaga kegiatan dua menit; jeda pindah domisili 24 jam. Aktivasi tidak mencetak uang/barang dan tidak menimpa migration 001–004. Versi migration yang sudah diterapkan tetap immutable.

Tick dunia berlangsung setiap **enam jam nyata**. World/economic tick masuk satu transaksi. Produksi pemain, pekerjaan, konstruksi dan shipment mengikuti **waktu nyata** dengan scheduler terpisah; restart memproses pekerjaan jatuh tempo tanpa menggandakan hasil. API memakai UTC; antarmuka mengikuti zona browser.

Semua writer mengunci world terlebih dahulu. Pilihan ini cocok untuk alpha empat wilayah; benchmark beban closed alpha dan optimisasi lock masih diperlukan sebelum skala lebih besar.

## API dan keamanan

Dashboard mengambil snapshot konsisten melalui `GET /v1/economy?region_id=UUID&commodity=FOOD`. Data pribadi hanya disertakan untuk sesi sah. Endpoint kecil dari GDD juga tersedia: wallet, transactions, inventory, jobs, recipes, production-jobs, businesses/financials, markets/orderbook/prices/orders, transfers dan shipments. Lihat [kontrak API](docs/ECONOMY_V0.3.md).

Seluruh endpoint `/v1/governance` memerlukan sesi sah, termasuk pembacaan. Cookie v0.3 dipromosikan ke path `/v1` melalui pembacaan ekonomi. [Kontrak pemerintahan](docs/GOVERNANCE_V0.4.md) mencakup endpoint GDD, pengadaan dan pekerjaan publik. Pilihan pemilih tidak dikirim ke dashboard, audit publik, atau event feed; receipt hanya dikembalikan kepada pemilih sendiri.

Seluruh `/v1/social` juga memerlukan sesi dan karakter aktif. Akses ruang privat memeriksa domisili, keanggotaan atau peserta DM, termasuk saat koneksi SSE masih terbuka. Moderator organisasi tidak dapat membaca DM orang lain; review privat hanya melalui kasus laporan dan izin operator khusus. [Kontrak sosial](docs/SOCIAL_V0.5.md) menjelaskan endpoint, transaksi, cap reputasi dan batas implementasi.

Mutasi lokal memakai cookie HttpOnly/SameSite, JSON, Origin yang diizinkan, `X-CSRF-Token` dan `Idempotency-Key`. Akun terverifikasi memakai JWT Supabase dengan pemeriksaan signature/issuer/audience/expiry/role; invalid Bearer tidak pernah jatuh ke sesi lokal. Produksi memerlukan exact HTTPS `ALLOWED_ORIGINS`, menolak onboarding/cookie lokal dan role database pemilik schema. Backend memeriksa ownership, world, stock, balance dan capacity. Tabel kritis tidak membuka akses langsung kepada `anon`/`authenticated`; constraint antar-world dan guard audit berada di database. Tidak ada endpoint publik mint, burn, edit balance atau aktivasi modifier.

Profil yang sudah dimainkan tetap identitas **lokal** sampai pemilik menghubungkannya secara eksplisit ke akun Supabase terverifikasi. Alur JWT, pembuatan karakter atomik, pengaitan sekali, operator grant dan template role produksi sudah diimplementasikan; verifikasi akun/email/recovery nyata, provisioning operator, anti multi-account lanjutan dan uji staging/load masih menjadi gate sebelum publik. NUS adalah mata uang game tanpa pencairan uang nyata.

Untuk PostgreSQL eksternal, set `WORLD_DATABASE_URL` pada backend; `DATABASE_URL` diterima sebagai fallback. Launcher membaca root `.env.local` yang diabaikan Git; variabel proses yang sudah disetel mempunyai prioritas. Root `.env` tidak dimuat. Jangan memakai `NEXT_PUBLIC_*` untuk URL database. Lihat [.env.example](.env.example).

## Verifikasi

```powershell
npm run typecheck
npm run build
npm run test:api
npm run test:world:integration
node scripts/go.mjs vet ./...
npm run check:source
```

Tes integrasi memakai PostgreSQL nyata, membuat/membersihkan database `nusa_test_*` sendiri, dan tidak menghapus world utama. Regresi world/ekonomi mencakup 100 pembeli, 100 transfer, fault/retry, payroll, shipment dan replay 120 tick. Suite governance menambahkan 100 permintaan ballot bersamaan, pembatasan wilayah/jabatan, anggaran bersamaan, konflik riwayat pemilik, proyek terverifikasi, pemulihan sertifikasi, putaran lanjutan, payroll publik, privasi HTTP/SQL dan replay integrasi 12 tick.

Suite sosial/kehidupan mencakup relasi/block, domisili/scope, mandat koperasi, kontribusi/event/reward sekali, moderasi/SSE, panen/belajar/XP, blok aktivitas ganda, legacy linking dan kerja berulang dengan istirahat. Regresi terbaru kandidat read model lulus **69 test PostgreSQL tingkat atas**, termasuk runtime-role/ownership, HTTP journey, pemulihan energi dan batch rollback. Ini bukti kode lokal, bukan klaim seluruh perubahan sudah deployed. Hasil historis: [v0.5](docs/VERIFICATION_V0.5.md), [v0.5.2](docs/WORK_ENERGY.md), [hardening v0.6](docs/LOCAL_HARDENING_V0.6.md). Hasil hosted dan gate yang belum selesai: [status GDD](docs/GDD_V0.6_STATUS.md).

`test:api` melewati tes PostgreSQL jika `WORLD_TEST_DATABASE_URL` tidak diset; gunakan `test:world:integration` untuk bukti database nyata. Filter didukung: `npm run test:world:integration -- -run HTTPAuth`.

Regresi awal arsitektur v0.6 menambah tiga test PostgreSQL: karakter atomik/concurrency/rollback, HTTP JWT/envelope/ownership dan pemulihan lease/privasi outbox. Hardening berikutnya meluluskan 60 test PostgreSQL pada regresi lengkap, lalu satu test tambahan batas izin runtime pada database terisolasi. Ada 12 test Auth/Realtime, 8 test proxy server dan 5 unit test perintah staging. Lihat [verifikasi v0.6](docs/VERIFICATION_V0.6.md).

Staging tersedia di **[nusa-staging.vercel.app](https://nusa-staging.vercel.app/id)**. Pada 2 November 2026, frontend Vercel production dan pertukaran WIF nyata ke API Cloud Run privat sudah terverifikasi; database memakai Supabase dengan 9 migrasi serta login API/worker terpisah tanpa akses Auth. JWT pemain palsu/tanpa sesi ditolak 401, akses anonim langsung ke Cloud Run ditolak 403, dan audit ledger/saldo/inventory tetap tanpa selisih. Worker IAM-private kini dipanggil Cloud Scheduler setiap menit: tiga eksekusi otomatis HTTP 200 terverifikasi, tick dunia 2, antrean/outbox kosong dan supply tetap. Aktivitas berwaktu diproses otomatis; **private Broadcast masih nonaktif**. [Bukti worker otomatis](artifacts/v06-scheduler-cloud-execution.json). Pemilik sudah mengonfirmasi login akun lama dan pembuatan karakter online; perjalanan E2E-001 penuh belum diuji. Dunia lokal tetap terpisah dan tidak direset. [Status staging](docs/STAGING_SETUP_V0.6.md) · [Hasil frontend/WIF](docs/STAGING_FRONTEND_CLOUD_REVIEW_V0.6.md).

[Verifikasi v0.5](docs/VERIFICATION_V0.5.md) · [Verifikasi v0.4](docs/VERIFICATION_V0.4.md) · [Verifikasi v0.3](docs/VERIFICATION_V0.3.md) · [Roadmap](docs/ROADMAP.md) · [Fondasi P0](docs/WORLD_FOUNDATION_P0.md) · [Demo lama](docs/LEGACY_DEMO.md)
