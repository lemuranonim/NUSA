# Review akses runtime staging NUSA

Target: Supabase `hedaedikezigythywwsj`, database `postgres`. Ini terpisah dari dunia lokal pada port 55432.

Operasi yang siap dijalankan: `npm run staging:check -- --provision-runtime`.

| Penerima | Grup | Tujuan |
| --- | --- | --- |
| `nusa_api_staging` | `nusa_api_runtime` | Koneksi SQL proses API staging |
| `nusa_worker_staging` | `nusa_worker_runtime` | Koneksi SQL proses worker staging |

Grup menerima USAGE pada schema `world`, `core`, `game`, `economy`, `governance`, `governance_private`, `social`, `life`, `communication`, `localization`, `ops`; SELECT/INSERT/UPDATE/DELETE tabel, pemakaian sequence, eksekusi fungsi, serta policy RLS untuk proses server. Izin ini memungkinkan backend menjalankan transaksi game; kebocoran password runtime dapat membahayakan data game. Batas identitas/domain tetap diperiksa Go.

Login tidak menjadi superuser, pemilik schema, pembuat database/role, replication atau BYPASSRLS. Tidak ada pemberian akses schema Auth/provider, role browser, atau invocation publik. Tidak ada reset password pemilik Supabase. Grup API/worker saat ini memiliki cakupan schema game yang sama; pemisahan yang lebih rinci per tabel belum diterapkan.

Password acak independen dibuat lokal dan disimpan sebelum commit dalam file root `.env.staging.runtime.local`, diabaikan Git dan upload cloud. File dipertahankan untuk retry tanpa rotasi. URI/password tidak dicetak. Operasi ini belum mengirim kredensial ke Google/Vercel; penyimpanan pada Google Secret Manager merupakan langkah deployment terpisah.

Prasyarat dan verifikasi: tujuan proyek dipatok, TLS `verify-full`, tepat 9 migrasi, penolakan pengambilalihan login yang sudah ada tanpa file privat, serta pemeriksaan koneksi setiap login setelah commit. Pengujian PostgreSQL lokal terisolasi membuktikan akses game dan penolakan hak owner/Auth. Kegagalan verifikasi sesudah commit harus ditinjau karena role mungkin sudah terbentuk.

Status: pemilik memberi persetujuan khusus **Setujui akses runtime staging**. Eksekusi selesai `2026-11-01T18:11:30.5272815Z` (2 November 2026 UTC+7). Dua koneksi login berhasil diverifikasi: tidak elevated/owner dan tidak dapat SELECT `auth.users`. Password tersimpan privat tanpa dicetak/dirotasi. Bukti `artifacts/v06-staging-runtime-provision.log`. Penolakan awal sudah terselesaikan oleh izin khusus ini.
