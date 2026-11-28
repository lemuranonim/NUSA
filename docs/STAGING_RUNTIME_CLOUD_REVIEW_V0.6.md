# Review aktivasi backend privat NUSA

Tahap build selesai. Pemilik telah memberi persetujuan khusus **“Setujui backend privat dan uji worker”** untuk memindahkan kredensial runtime ke Google, memberi akses secret terpisah, menjalankan backend privat dan satu uji worker. Pelaksanaan serta hasil verifikasi dicatat di `artifacts/v06-cloud-runtime-execution.json`.

Target tunggal: proyek **nusa-staging-hedaedike / 299028666737**, region **europe-west1**. Image wajib dipatok pada hasil build yang sukses:

`europe-west1-docker.pkg.dev/nusa-staging-hedaedike/nusa/game@sha256:221d7a670e6847766d8a3dab6304d1ce815868075a8018f000f53e22bffb6f6b`

## Data dan penerima

| Data dari file privat lokal | Tujuan baru | Penerima dengan Secret Accessor |
| --- | --- | --- |
| URI login `nusa_api_staging` dari `.env.staging.runtime.local` | Secret Manager `nusa-api-database-url`, versi 1, proyek NUSA | Hanya `nusa-api@nusa-staging-hedaedike.iam.gserviceaccount.com` |
| URI login `nusa_worker_staging` dari file yang sama | Secret Manager `nusa-worker-database-url`, versi 1, proyek NUSA | Hanya `nusa-worker@nusa-staging-hedaedike.iam.gserviceaccount.com` |

URI mengandung password runtime yang sudah disetujui dan dibuat sebelumnya; ini bukan password pemilik/migrator Supabase. URI tidak ditulis ke chat, source, log atau paket upload. Saat disimpan di Google, hanya lokasi CA pada query URI diubah menjadi `/nusa/supabase-ca.crt`; `sslmode=verify-full`, host proyek, login dan password dipertahankan. Secret memakai enkripsi terkelola Google dan replikasi otomatis. Login tidak dirotasi.

Secret Accessor diberikan pada masing-masing secret, bukan pada seluruh proyek. Build SA dan Vercel tidak mendapat akses secret/database. Kebocoran secret atau kompromi proses runtime dapat membahayakan data game sesuai cakupan role SQL-nya; role tersebut tidak memperoleh akses tabel Auth atau hak owner.

## Resource dan eksekusi

- API `nusa-api-staging`, identitas `nusa-api@...`, IAM invocation tetap wajib, tanpa `allUsers`/`allAuthenticatedUsers`. Min instances 0, max instances 1 pada layanan dan revisi, CPU 1, RAM 512 MiB, concurrency 20, timeout 30 detik, koneksi SQL maksimum 6.
- Worker Job `nusa-scheduled-actions-staging`, identitas `nusa-worker@...`, satu task/parallelism 1, CPU 1, RAM 512 MiB, timeout 120 detik, maksimum 2 retry dan koneksi SQL 6. Satu eksekusi manual untuk smoke test; tidak membuat scheduler atau loop berulang.
- Memakai image yang sama dengan command `/nusa/api` dan `/nusa/worker --job=all`. Runtime tidak menjalankan migrasi/seed ulang.
- Konfigurasi Auth memakai Supabase URL/publishable key yang sudah diberikan pemilik. Broadcast tetap nonaktif. Tidak ada service-role key Google/Supabase atau JSON key baru.
- Domain Vercel belum tersedia. Origin sementara `https://nusa-staging.invalid` sengaja tidak memberikan akses browser pemain; origin frontend nyata akan ditetapkan setelah proyek Vercel tersedia. Tahap ini mengaktifkan dan menguji backend privat, belum permainan hosted yang siap dipakai pemain.
- Verifikasi mencakup readiness, penolakan invocation anonim, hasil satu worker, log yang disanitasi dan invariant ledger/inventory. Worker dapat menyelesaikan tick/job yang memang jatuh tempo pada dunia uji staging. Dunia lokal pada 55432 tetap dipertahankan.

Manifest konkret tanpa password:

- `artifacts/v06-cloud-run-api.review.yaml`, SHA256 `479D15F5069D567705F993ECBBDAC1DDC6864EA187BED5A550E0BCD493C44730`
- `artifacts/v06-cloud-run-worker.review.yaml`, SHA256 `F1930C5DF4A0598D854C1D85EC29F7D7F3D6955D6F1D8C12580BBB4DBF88A35A`

Nama secret/versi yang sudah ada atau image digest yang berbeda harus ditinjau sebelum meneruskan. Jangan menimpa nilai secret yang tidak dikenal.

Biaya tetap mengikuti pemakaian dalam tujuan uji Rp50.000/bulan. Tidak menyimpan kontrol biaya, cap atau alert karena pemilik sebelumnya memilih menundanya. Tahap ini tidak membuka API publik, mengunggah frontend, memberi grant WIF/Vercel atau mengubah redirect Auth.

Status pelaksanaan 2 November 2026: **selesai dan terverifikasi**. Dua secret memiliki versi 1 Enabled; masing-masing policy secret hanya menambahkan Secret Accessor untuk SA yang bersesuaian. Hash kedua manifest remote cocok dengan review ini. API privat `nusa-api-staging-00001-xvr` Ready; invocation anonim menghasilkan 403, sementara readiness dan inspector terotorisasi menghasilkan 200. Policy IAM layanan tidak memiliki binding publik.

Satu eksekusi `nusa-scheduled-actions-staging-j627n` selesai sukses pada `2026-11-02T00:59:32.355452Z`: 1 task sukses, exit code 0, retry 0. Audit API sesudahnya (`2026-11-02T01:00:18.390371Z`) menunjukkan tick dunia 0 → 1, outbox ekonomi 4 → 0, serta unbalanced journals, balance mismatches dan inventory mismatches tetap 0. Query log ERROR khusus execution ini tidak mengembalikan entri. Tidak ada eksekusi worker kedua atau build tambahan.

Bukti: `artifacts/v06-cloud-runtime-execution.json`, `artifacts/v06-runtime-after-worker-observed.txt`, `artifacts/v06-worker-task-observed.txt` dan `artifacts/v06-worker-cloud-success.png`. Frontend, WIF dan scheduler belum diterapkan. Tidak ada kontrol biaya yang disimpan.
