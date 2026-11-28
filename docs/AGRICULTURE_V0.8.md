# Agriculture Core v0.8

Paket pertama mengikuti [blueprint gabungan](BLUEPRINT_KONSOLIDASI.md). Keputusan alpha berikut dipilih saat implementasi untuk membentuk satu alur yang dapat dimainkan. Parameter tercatat sebagai ruleset `0.8.0-agriculture.1` dan disalin ke setiap siklus tanaman.

## Aturan alpha

| Parameter | Nilai |
| --- | --- |
| Komoditas pertama | GRAIN, ditampilkan sebagai gabah |
| Benih | 1 GRAIN dari inventory tersedia di wilayah petak |
| Pembelian benih | Order beli pada pasar GRAIN di domisili, memakai saldo dan stok penjual yang tersedia |
| Hak kelola | Sewa satu petak selama 7 hari nyata, 30 NUS ke kas wilayah |
| Batas hak kelola | Maksimal 3 petak aktif atau masih berisi tanaman per karakter |
| Kapasitas | Satu petak memakai satu unit FARM_LAND bersama produksi usaha |
| Perpanjangan | Tersedia mulai 24 jam sebelum akhir sewa atau sesudahnya, dibayar untuk 7 hari berikutnya |
| Penanaman | 5 energi, 1 GRAIN dan 2 air wilayah |
| Pertumbuhan | 300 detik nyata, disimpan sebagai planted_at dan ready_at |
| Perkiraan hasil | Yield pertanian yang tersedia, memakai base 5, kondisi tanah/cuaca/infrastruktur dan bonus skill sampai 2, dibatasi 2–20 GRAIN |
| Panen | Tindakan pemain setelah ready_at, 5 energi, hasil GRAIN, 15 XP dan +1 agriculture |
| Setelah sewa habis | Tanaman yang masih ada tetap mengikat kapasitas dan dapat dipanen pemilik. Penanaman berikutnya membutuhkan sewa yang cukup hingga siap panen |

Penanaman dan panen adalah tindakan tenaga singkat. Saat kontrak kerja, belajar, panen dasar atau kegiatan tenaga pribadi lain berjalan, kedua tindakan mengikuti pemeriksaan kesibukan bersama. Pertumbuhan tanaman berlangsung pasif sehingga pemain dapat mengerjakan aktivitas lain selama menunggu.

Hak kelola dan penanaman mengikuti domisili aktif. Histori petak serta hasil tanaman sebelumnya tetap dimiliki karakter setelah perpindahan domisili. Panen dikreditkan ke inventory di wilayah petak. Pasar wilayah menyediakan pengiriman/perdagangan untuk stok yang berada di wilayah berbeda.

## Alur pemain

1. Masuk ke NUSA dan buka Pertanian dari navigasi utama, atau tautan pengelolaan petak pada aktivitas Bertani di Beranda.
2. Sewa satu petak dan periksa masa berlakunya.
3. Beli gabah untuk benih melalui penawaran pasar, atau gunakan gabah yang sudah ada di inventory.
4. Tanam dan lihat perkiraan hasil serta waktu siap panen.
5. Keluar dan masuk kembali. Halaman menghitung kesiapan dari waktu server dan data siklus yang tersimpan.
6. Panen. Hasil dan XP masuk satu kali.
7. Jual kepada penawaran beli yang tersedia atau pasang harga melalui Pasar. Simpan sebagian gabah untuk benih berikutnya.

Harga, ketersediaan dan pengisian order mengikuti pasar. Receipt order menunjukkan jumlah yang terisi. Kondisi penawaran berubah dapat menghasilkan pengisian sebagian atau pembatalan sisa order IOC.

## Data dan transaksi

Migrasi tambahan `010_agriculture_core.sql` menambahkan `life.farm_rulesets`, `life.farm_plots`, `life.farm_leases` dan `life.crop_cycles`. Riwayat sewa dan bukti tanaman dilindungi trigger. Foreign key mengikat world, pemilik, wilayah, petak, jurnal dan inventory movement.

Sewa, tanam dan panen memakai `Economy.Command`, transaksi world yang sama dan idempotency key. Biaya sewa menggunakan double-entry ledger. Benih dikonsumsi melalui inventory movement, hasil panen ditambahkan melalui bridge ekonomi dan pengalaman melalui life experience events. Index satu tanaman aktif per petak serta bukti inventory unik membatasi panen ganda.

GET menggunakan transaksi read-only dengan snapshot yang konsisten dan batch untuk daftar petak, kuotasi serta histori. Hak setiap petak diperiksa di server. Daftar petak didahulukan untuk hak aktif/tanaman yang masih ada, diikuti histori terbaru.

Pertumbuhan menggunakan timestamp tersimpan. Pemain memanen secara manual setelah ready_at. Worker untuk aktivitas lain tetap memakai jadwal yang tersedia. Bukti keuangan dan inventory dapat diperiksa dengan inspector bersama.

## API

| Metode | Endpoint | Isi / hasil |
| --- | --- | --- |
| GET | `/v1/life/farm` | Ruleset, domisili, gabah tersedia, kuotasi pasar, petak dan histori milik pemain |
| POST | `/v1/life/farm/leases` | `{}` untuk petak baru, `{plot_id}` untuk perpanjangan, menghasilkan receipt sewa |
| POST | `/v1/life/farm/plant` | `{plot_id}`, menghasilkan cycle_id, ready_at dan output_quantity |
| POST | `/v1/life/farm/harvest` | `{cycle_id}`, menghasilkan receipt hasil dan XP |
| POST | `/v1/economy/orders` | Pembelian gabah untuk benih dan penjualan hasil melalui kontrak pasar yang tersedia |

Autentikasi, Origin, CSRF untuk sesi cookie, idempotency, rate limit dan response envelope mengikuti middleware aplikasi. Input ID harus UUID dan field tambahan ditolak.

## Penerimaan paket

- Sewa membayar tepat satu jurnal dan replay menghasilkan receipt yang sama.
- Pemain hanya melihat dan mengelola petaknya sendiri.
- Input yang kurang membatalkan seluruh biaya energi, benih dan air dalam transaksi.
- Tanaman dapat dibaca kembali dari layanan baru dan siap pada batas waktu server.
- Percobaan panen bersamaan hanya memberi satu hasil dan satu hadiah XP.
- Hasil dapat diperdagangkan dengan saldo, inventory, escrow dan fee pasar yang tersedia.
- Sewa dan produksi usaha berbagi kapasitas lahan.
- Migrasi berulang mempertahankan data serta bukti tanaman.
- UI Indonesia/Inggris dapat dipakai pada desktop dan HP.
- Pemeriksaan akun, ledger, inventory dan alur lintas domain lulus sebelum rilis.

Paket Agriculture Core aktif sejak 9 November 2026 di [Pertanian NUSA staging](https://nusa-staging.vercel.app/id/agriculture), dengan [versi Inggris](https://nusa-staging.vercel.app/en/agriculture). Pengujian lokal, alur hosted dengan replay/login baru serta tombol UI sewa, beli, tanam dan panen lulus. Hasil dan XP bertahan setelah muat ulang; inspector akhir menunjukkan nol selisih jurnal, saldo dan inventory. Viewport desktop dan ponsel diuji melalui browser; perangkat fisik serta balancing jangka panjang tetap menjadi pekerjaan tersendiri.

Bukti rinci tercatat pada [catatan rilis](STAGING_AGRICULTURE_REVIEW_V0.8.md) dan `artifacts/v08-agriculture-execution.json`. Penyelesaian paket ini tidak menutup seluruh gate GDD v0.6/v0.6.1 atau perluasan sandbox v0.8 seperti mastery, pekerja, musim dan aksi massal.
