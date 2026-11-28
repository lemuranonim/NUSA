# Scope dan arsitektur v0.1

Sumber kebutuhan: blueprint Project NUSA pada tautan di README, dibaca 31 Oktober 2026 (Asia/Bangkok).

## Keputusan teknis

Next.js menjadi client responsif. Go modular monolith menjadi satu-satunya penentu saldo, item, XP, suara dan pembangunan. Browser hanya mengirim intent; angka reward di JSON request ditolak sebagai field yang tidak dikenal. Polling 10 detik menggantikan transport realtime pada slice ini.

Semua mutation masuk `Store.Update`: clone state → validasi intent → mutasi → validasi invariant → commit. Mode file memakai mutex satu proses, file sementara, fsync dan rename. Mode PostgreSQL memakai row lock di transaksi database. Handler baru mengirim sukses setelah commit selesai. File mode tidak mendukung banyak proses; PostgreSQL diperlukan untuk itu.

Ledger mencatat satu transfer dengan source dan destination untuk setiap perubahan uang. Total seluruh wallet termasuk `mint` selalu nol. `mint` boleh negatif dan mengukur penciptaan uang; `sink` tidak masuk uang beredar. Pajak, simpanan koperasi dan belanja proyek merupakan transfer. Pelatihan adalah sink. Pemberian modal baru dan top-up ekonomi NPC merupakan faucet. Ini model akuntansi prototipe, belum jurnal akuntansi institusional.

Listing mengurangi inventory saat barang dipindahkan ke escrow. Pembelian mengurangi sisa escrow dan memindahkan pembayaran, pajak dan barang dalam commit yang sama. Harga dibaca dari order server, bukan dari request pembeli. Belum ada logistik antarwilayah atau NPC yang membeli lapak pemain secara otomatis; uji jual-beli pemain membutuhkan dua sesi browser.

Idempotency disimpan per karakter dan key dengan fingerprint seluruh intent. Key sama + intent sama tidak mengulang aksi; key sama + intent berbeda menghasilkan 409. Receipt tidak dieviction agar retry lama tidak menghasilkan pembayaran ganda. UI mempertahankan key setelah kegagalan koneksi dan meminta retry yang aman. Pembatasan ukuran/retensi receipt perlu dirancang saat normalisasi database.

Tick memakai indeks `floor(unix_time / tick_seconds)` dan `lastTick` persisten. Worker memproses paling banyak 96 tick per transaksi untuk menghindari satu catch-up yang terlalu panjang. Semua instance memeriksa indeks lagi di dalam lock, jadi tick bersamaan tidak diproses dua kali. Cuaca dan harga mengikuti rumus deterministik. Stok NPC menggunakan pasokan dan konsumsi agregat per wilayah; belum model household/cohort penuh.

Supabase Auth hanya untuk verifikasi identitas; saldo dan inventory tidak bisa diubah lewat client Supabase. Cookie game adalah HttpOnly, SameSite Strict dan Secure pada produksi, dengan sesi produksi 1 jam. Mutasi memerlukan Origin yang tepat. Role/ban/revocation, multi-account detection dan moderasi belum cukup untuk closed alpha. Rate limiter in-memory per instance bukan pengaman terdistribusi.

## Endpoint

| Method | Endpoint       | Fungsi                                                                            |
| ------ | -------------- | --------------------------------------------------------------------------------- |
| GET    | `/api/health`  | Liveness dan mode                                                                 |
| GET    | `/api/world`   | Wilayah publik + view privat milik pemegang cookie                                |
| POST   | `/api/session` | `{name, regionId, accessToken?}`; membuat sesi lokal atau exchange token Supabase |
| DELETE | `/api/session` | Menghapus cookie sesi                                                             |
| POST   | `/api/actions` | Intent tindakan; memerlukan cookie, Origin dan `Idempotency-Key`                  |

Intent tersedia: `harvest`, `work`, `learn`, `volunteer`, `list` (`item,quantity,price`), `buy` (`target,quantity`), `cancel` (`target`), `post` (`text`), `cooperative`, `propose` (`target` jenis proyek), `vote_project` (`target`), `run` (`target` program), `vote_election` (`target` kandidat).

View publik tidak memuat daftar karakter, wallet privat, ledger pemain lain atau receipt. Feed dan nama penjual adalah konten publik wilayah. Chat warga tidak diterjemahkan. Sistem memakai enum terpisah dari teks UI sehingga bahasa tidak mengubah aturan.

## Verifikasi dan batas

Unit/integration test dengan file store menguji invariant dan concurrency nyata lewat goroutine. Test auth menggunakan HTTP server tiruan, tidak membuktikan konfigurasi Supabase eksternal. PostgreSQL adapter terkompilasi, tetapi memerlukan database nyata untuk integration test. UI harus diuji lewat browser untuk onboarding, aktivitas, transaksi, komunitas, governance, bahasa dan viewport ponsel. Tidak ada klaim load test/anti-cheat siap produksi.
