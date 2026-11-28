# Verifikasi World Foundation P0 v0.2

Dijalankan 31 Oktober 2026, Asia/Bangkok. Runtime: Go 1.27.3, PostgreSQL 18.2, Next.js 16.4.3, React 19.3.1, Windows. Semua integration test menggunakan database baru `nusa_test_*` yang dibersihkan setelah tes; database utama `nusa_world` dan save demo dipertahankan.

## Pemeriksaan yang lulus

- `npm run typecheck`.
- `npm run build`: route `/` dan `/demo` berhasil diprerender.
- `npm run test:api`: tes demo dan engine P0 lulus. Test database pada command ini dilewati tanpa environment integration; bukti PostgreSQL berasal dari command berikut.
- `npm run test:world:integration`: **7 integration test PostgreSQL lulus**, termasuk 12 subkasus HTTP. PostgreSQL sungguhan digunakan, bukan mock atau JSON store.
- `npm run build:world`.
- `node scripts/go.mjs vet ./...`.

Satu build Windows dalam sandbox gagal membuat direktori cache `.next` dengan `EPERM`. Build ulang dengan izin filesystem yang sesuai berhasil; tidak diperlukan perubahan source untuk kegagalan tersebut.

## Bukti perilaku backend

| Tes | Hasil |
|---|---|
| Migrasi/seed/integrity | 9 region, 16 cohort, 20 resource dan 20 stock rows. Parent salah, stok negatif, employment tidak valid, jumlah cohort tidak konsisten dan edit versi immutable ditolak database. Migrasi/seed ulang mempertahankan epoch/state. |
| 100 tick attempts bersamaan | Tepat 1 commit, 1 tick row dan 1 outbox event; world version naik sekali. Unique constraint menolak tick duplikat. |
| Crash sebelum commit | Trigger fault-injection mengabort transaksi setelah delta state disiapkan. Hash, tick count, history dan outbox tetap seperti sebelumnya. |
| Restart sesudah commit | Pool/repository ditutup dan dibuka kembali. Retry untuk tick yang sama tidak mengulang efek state dan hash tetap sama. |
| Replay deterministik | Dua database terpisah, seed/epoch/ruleset sama, 120 tick. Hash hasil serta input hash identik pada setiap tick; hash chain tersambung. |
| Catch-up/pause | Batas 4 tick per run menghasilkan urutan 4, 4, 2, 0 untuk 10 tick tertinggal. World paused tidak maju. |
| Scheduler | Worker Go terjadwal memproses due tick dan berhenti melalui context cancellation tanpa merusak state. |
| Read API | Health/readiness, world, tick history, regions/filter, overview/resources/history dan metrics berhasil. Region tidak dikenal 404; mutation pada read endpoint 405; timestamp tick diterbitkan UTC. |
| Pure engine | Tidak memutasi input; hasil tetap identik saat urutan collection dibalik; invariant dipertahankan selama 120 tick. Regenerasi tidak melampaui kapasitas dan tidak menciptakan komoditas. |

S01 idle/replay di sini hanya mencakup aturan **P0 lingkungan**. Ini bukan bukti balancing ekonomi lengkap. S02 shock pertanian, S03 logistik, dan S04 100 transaksi uang/item belum dinyatakan selesai; pasar/produksi/shipment v0.2 belum dibuat. Percobaan bersamaan di atas adalah **tick attempts**, bukan 100 transaksi marketplace.

## Uji aplikasi yang dijalankan

- HTTP 200 pada `/` dan `/demo` setelah production build.
- Explorer menampilkan Samudra → Arunika → Cendana/Mandala dan 4 desa/kelurahan; total NPC **10.100**, terpisah dari karakter demo.
- Memilih Puspasari mengubah profil menjadi populasi 3.700, infrastruktur 85, kapasitas lahan 100, kapasitas industri 250, tanah 35/100 dan air 600/1.000.
- Cohort dan resources tabs memakai data region terpilih. UI Indonesia/Inggris mempertahankan state yang sama.
- Layout desktop 1280 × 900 dan ponsel 390 × 844 diperiksa. Tidak ada overflow horizontal; tombol hero berbahasa Inggris berada di dalam panel sesudah perbaikan tinggi panel.
- Saat World API direstart, world ID, epoch `2026-10-30T22:50:25Z`, tick 0 dan hash `d959948ab74e663819733c8719636fde3bb61fecb69712a948db241bd27b25c7` identik sebelum/sesudah. Tidak ada tick enam jam yang jatuh tempo selama pemeriksaan tersebut; scheduler yang benar-benar memproses due tick diuji dalam integration test.
- Demo v0.1 tetap memuat Arga Pratama: saldo 1.240, reputasi 2, XP 29 dan proyek irigasi selesai, melalui cookie/session key lama.
- Screenshot lokal: `artifacts/nusa-p0-desktop.jpg`.

## Batas yang masih berlaku

Outbox sudah atomik tetapi publisher belum tersedia. Nilai cohort/usia kerja/employment tertentu adalah asumsi balancing yang ditandai dalam seed. P0 tidak menghitung produksi, konsumsi, harga, politik atau welfare dinamis. Supabase cloud, role production yang dibatasi lebih lanjut, backup/PITR dan deployment belum diverifikasi. Seluruh bukti PostgreSQL di atas berasal dari cluster development proyek.
