# Verifikasi Economic Alpha v0.3

Dijalankan 31 Oktober 2026, Asia/Bangkok. GDD v0.3 dibaca lengkap sampai bagian 19. [Tautan Share terbaru](https://chatgpt.com/share/6ae586c9-646c-83ec-8ee8-e1aa1651fc0b) kemudian dicocokkan dengan sumber yang dipakai untuk implementasi: seluruh teks ekonomi identik setelah normalisasi whitespace. [Salinan Share terverifikasi](sources/nusa-gdd-v0.3.share-verified.txt) disimpan bersama [salinan awal](sources/nusa-gdd-v0.3.rendered.txt). Tidak ditemukan perubahan v0.3 yang membutuhkan revisi implementasi.

## Pemeriksaan kode

`npm run build` lulus (termasuk TypeScript), `npm run test:api` lulus, `node scripts/go.mjs vet ./...` lulus. Tidak ada dependency aplikasi baru; Prettier hanya tooling sementara. Paket root/web: 0.3.0.

`npm run test:world:integration` lulus terhadap PostgreSQL 18 nyata: tujuh tes world dan lima belas tes ekonomi tingkat atas. Fixture membuat/membersihkan database `nusa_test_*` sendiri, terpisah dari world utama.

## Acceptance test GDD

| ID | Bukti |
|---|---|
| ECO-001 | Transfer kapital/antaraktor, saldo source/tujuan, supply tetap |
| ECO-002 | 100 transfer serentak dari saldo 10; tepat 10 sukses, tanpa overdraft |
| ECO-003 | Buy tanpa dana tidak meninggalkan escrow parsial |
| ECO-004 | 100 pembeli untuk 10 barang; tepat 10 fill |
| ECO-005 | Price-time/FIFO, partial fill/cancel berulang; refund sekali |
| ECO-006 | Fault outbox settlement membatalkan uang/stok/trade; retry hanya satu trade |
| ECO-007 | Produksi tanpa input ditolak, tanpa output |
| ECO-008 | Planner/tick tidak membayar upah dari kas yang tidak tersedia |
| ECO-009 | Retry shipment menghasilkan satu delivery event/stok tujuan |
| ECO-010 | Efek pertanian 70% menurunkan output/supply pada tick aktif; expiry kembali normal |
| ECO-011 | Fee masuk treasury, seluruh jurnal seimbang |
| ECO-012 | Dua ekonomi menjalani 120 tick dengan stok/saldo/audit/supply valid |
| ECO-013 | Region/aktor/FK lintas world ditolak |
| ECO-014 | Auth/CSRF/ownership/guard database; tidak ada route edit ledger |
| ECO-015 | Hash ekonomi identik di setiap tick pada dua database berinput sama |

Tambahan: 120 command buy/sell/IOC/cancel yang dihasilkan dengan seed tetap dan invariant diperiksa berulang; mint/burn internal beralasan; outbox retry tanpa feed ganda; proyek funded→construction→completed dengan settlement budget/efek jalan; snapshot rute tidak berubah retroaktif; cancel/payroll/restart/fault produksi.

Tes P0 tetap mencakup 100 tick attempts simultan, scheduler, bounded catch-up/pause, relasi/cohort/immutability, rollback/restart dan replay lingkungan. Tick attempts berbeda dari transaksi ekonomi; keduanya diuji.

## Aktivasi pada world lama

API sesudah migrasi/aktivasi, sebelum aksi browser:

| Field | Nilai |
|---|---|
| World ID | `93432424-0ecb-586c-85d8-eb0efe22fa50` |
| Epoch UTC | `2026-10-30T22:50:25Z` |
| Last tick | `0` |
| World hash | `d959948ab74e663819733c8719636fde3bb61fecb69712a948db241bd27b25c7` |
| Money supply | 10.000.000 NUS |
| Produsen / permukiman | 20 / 4 |
| Balance / inventory audit mismatch | 0 / 0 |

Identitas, epoch dan hash sama dengan P0 sebelumnya. Produksi browser kemudian mengubah resource/versi world sesuai aksi, tanpa mengganti identitas/epoch. Bootstrap tidak dijalankan ulang saat restart.

## Browser

Production build `/economy` diuji melalui browser:

- Arga Pratama di Sumberjati menerima 2.000 dari reserve, lalu mengambil kontrak kerja lima menit/upah 50 yang didanai employer.
- Setelah lima menit nyata, worker membayar 50 NUS; UI menampilkan kontrak Completed dan saldo pribadi 855 setelah belanja/pendirian usaha. Reload/restart tidak membayar ulang.
- Membeli tiga FOOD pada resting price 24: gross 72, fee 1 ke treasury.
- Mengirim satu FOOD ke Mekarjaya: biaya 23, satu transit, dua tetap di asal.
- Mendirikan Tani Sumberjati: modal 1.000 ke usaha, fee 100 ke publik, cash terpisah.
- Memulai dua batch GRAIN (output tujuh), membatalkan/refund upah, lalu memulai satu batch.
- Mengusulkan rute Sumberjati→Tirtaasri: commitment 20.000, pengadaan 850, konstruksi tetap pending satu jam.
- Indonesia/Inggris serta desktop/seluler diperiksa. Tidak ada page horizontal overflow; tabel/chip komoditas memakai scroll lokal.

Completion panjang diuji dengan clock fixture PostgreSQL. Waktu world utama tidak dimajukan untuk screenshot; tick utama enam jam belum jatuh tempo selama pemeriksaan. Hasil ini bukan klaim balancing/load test closed alpha 100 pemain yang menjalankan semua gameplay sekaligus.

Restart server nyata mempertahankan world ID, epoch, tick, world hash, supply 10.000.000, reserve 998.000, 21 produsen, tiga trade dan komitmen proyek 20.000. Bukti publik: `artifacts/economy-before-restart.json` / `artifacts/economy-after-restart.json`. Browser tidak melaporkan console error.

[Keputusan dan batas alpha](ECONOMY_V0.3.md). Screenshot: `artifacts/nusa-v03-desktop.jpg`, `artifacts/nusa-v03-mobile.jpg`.
