# Rilis perbaikan pemulihan akun v0.6.1

4 November 2026. **Sudah dirilis:** fungsi database/grant terverifikasi, API `00006-jf2` Ready dengan traffic 100%, frontend `dpl_8wbKbZ4VUA3TfT8sY169uaxmz23w` Ready di `dub1`. Delapan probe recovery, enam smoke check, batas akses tiga akun dan audit worker lulus. UI live menolak alamat sintetis yang tidak terdaftar. Pemilik juga sudah mengonfirmasi kartu sukses, login dengan password baru dan progres yang sama. Rincian koreksi build dan jalur rilis yang benar-benar dipakai: [review koreksi](STAGING_AUTH_RECOVERY_CERT_REVIEW_V0.6.1.md). Rencana dan hasil: `artifacts/v061-recovery-release-plan.json`.

## Perilaku akhir

Setelah update password berhasil, halaman menampilkan judul **Kata sandi berhasil diperbarui**, kartu **Berhasil!**, dan tombol masuk dengan password baru. Halaman recovery tetap terpasang saat sign-out mengubah identitas pemain. Modul gameplay tetap dibuat ulang saat pemain berganti; uji UI memastikan state privat tidak terbawa.

Pada staging, permintaan email recovery lebih dahulu memanggil `POST /v1/auth/recovery-check`. Email yang tidak ada pada Supabase Auth mendapat `ACCOUNT_NOT_REGISTERED` dan pesan Indonesia/English di form; SDK pengiriman tidak dipanggil. Gangguan lookup menghentikan permintaan dengan error layanan, bukan dianggap email tidak terdaftar. Mode pengembangan lokal mempertahankan recovery netral dari provider karena database game lokal bukan sumber akun Supabase Auth. Konfirmasi signup tetap memakai alur provider yang sudah ada.

Alamat contoh yang diberikan pemilik ditemukan pada tabel pengguna Supabase Auth melalui pencarian UI. Memiliki akun Auth tidak memerlukan karakter. Supabase sendiri tidak mengirim recovery untuk email yang tidak ada, meskipun respons permintaannya netral: [dokumentasi resmi](https://supabase.com/docs/guides/auth/passwords#resetting-a-password).

## Izin database tambahan yang sudah disetujui

SQL: `deployments/supabase/auth-recovery-check.sql`, SHA256 `547c81a9aa8650474877e9746f84410beaded4e252caf89c71d963d0ea980e79`.

- Proyek tetap `hedaedikezigythywwsj`. Buat satu fungsi `core.auth_email_registered(text)`, `STABLE SECURITY DEFINER`, search path tetap `pg_catalog, pg_temp`.
- Fungsi hanya menjalankan SELECT EXISTS pada alamat email `auth.users` yang tidak dihapus dan bukan anonymous. Hasilnya satu boolean; tidak mengembalikan identitas, email lain, hash password, token atau profil.
- Hanya runtime `nusa_api_staging` mendapat EXECUTE selain pemilik fungsi/platform yang sudah berwenang. PUBLIC, anon, authenticated dan worker dicabut akses EXECUTE-nya. API/worker tidak mendapat SELECT langsung pada tabel Auth.
- Tidak mengubah baris Auth, karakter, uang, inventory atau seed. Tidak mengubah password, RLS, kebijakan konfirmasi email, SMTP, secret atau role keanggotaan.
- Terapkan memakai `node scripts/apply-staging-recovery-check.mjs --apply`. Script memuat koneksi migrator privat yang sudah ada, memverifikasi target/TLS, menolak SQL yang berubah atau fungsi lama yang berbeda, lalu memeriksa hak akses. Credential tidak dicetak atau dikirim ke Vercel/Cloud Shell.

**Risiko yang sudah disetujui pemilik:** pesan khusus “Email belum terdaftar” membuat status pendaftaran suatu alamat dapat diketahui pengunjung. Jalur publik dibatasi pada satu alamat per permintaan, origin yang diizinkan, batas bersama PostgreSQL 30 cek per menit UTC dan 3 cek per email per menit UTC. Bucket menyimpan hash email, bukan teks alamat. Ini pengungkapan boolean yang disengaja sesuai permintaan pemilik; bukan endpoint daftar akun. Akses ini melampaui grant 11 schema game yang disetujui sebelumnya; persetujuan tambahan diterima sebelum penerapan. Hasil ACL: `artifacts/v061-recovery-database-execution.json`.

## Build dan deployment

Source SHA256 `66a59cdebbf1590d1f9ed59910a1297f0a0fb818d1d62c82d9de851163295e66`, direktori `artifacts/staging-source-66a59cdebbf1590d`. API 126 file; frontend 61 file. Archive API SHA256 `f719ded42d1e3eb13df144f750417a0e11f1387d9de98b86f914d2d9e3777148`.

1. Terapkan fungsi dan verifikasi grant pada database NUSA yang sama.
2. Unggah archive API serta helper tanpa credential ke Cloud Shell proyek `nusa-staging-hedaedike`; helper `artifacts/v061-recovery-cloud-rollout.py`, SHA256 `f5b880a29aec833eaf70b786ef6936900f48ce3927a4c541b5ebde41315d72e8`. Mode stage memeriksa hash, traversal/symlink, 126 file, API masih `00004-gmw`, private IAM dan snapshot konfigurasi.
3. Satu Cloud Build privat, timeout 600 detik, image `europe-west1-docker.pkg.dev/nusa-staging-hedaedike/nusa/game:v061-recovery-66a59cdebbf1590d`. Marker intent mencegah build/update ganda.
4. Update hanya image API, dipatok ke digest hasil build. Verifikasi konfigurasi runtime, URL, IAM dan worker tetap sama; traffic revision Ready 100%.
5. Deploy frontend snapshot tersebut ke proyek Vercel `nusa-staging`, team `luksuri-reka`, region `dub1`, memakai WIF/config yang sudah ada. Tidak ada URI database atau key server Supabase ke Vercel.
6. Verifikasi eligibility positif/negatif tanpa mengirim email, UI alamat tak terdaftar, smoke akses dan kepemilikan, lalu pemilik menguji reset nyata dengan mengisi password sendiri.

Worker, scheduler, game migrations 001–009 dan kontrol biaya dipertahankan. Tidak ada IAM/secret baru. Build/image/deployment menggunakan resource sesuai pemakaian; target uji Rp50.000/bulan tetap tanpa hard cap. Total tagihan terbaru belum diaudit.

Rollback kode: kembalikan frontend ke `dpl_BxisjQZot7HPGzB6esXAeiPZURxm`, kemudian image API `00004-gmw` (digest `sha256:f2c93e970e5624341c9d60d6a0ed62aeb24b5602e4c3c68145f2cdc50d20d704`). Fungsi tambahan tidak menulis data; rollback kode tidak memerlukan restore database.

## Bukti lokal

- 74 tes regresi tingkat atas lulus, nol gagal: `artifacts/v061-recovery-regression.log`.
- Tes PostgreSQL membuktikan API hanya dapat memanggil fungsi, tidak membaca tabel Auth; anon/authenticated/worker tidak dapat memanggil fungsi. Kasus aktif, tidak ada, dihapus, anonymous dan input injeksi tercakup.
- Tes handler mencakup input invalid, format error API, gangguan database, origin tidak diizinkan dan rate limit persisten. Tidak ada handler ini yang mengirim email.
- 16 tes Auth/Realtime lulus, TypeScript, build produksi frontend, Go vet dan build Linux API lulus.
- Fixture browser memakai komponen AccountRecovery/NusaProvider aktual dengan adaptor Auth/HTTP sintetis: status sukses tetap terlihat setelah sign-out; email tidak terdaftar ditolak dengan 0 panggilan provider; pergantian pemain menghapus state privat.
- Screenshot: `artifacts/v061-recovery-success-local.png`, `artifacts/v061-recovery-unknown-email-local.png`. Fixture bukan bukti versi staging sudah diperbarui.

Pemilik sebelumnya melaporkan email recovery masuk, password baru bisa login dan karakter/progres tetap sama. Perbaikan pesan akhir sudah dirilis dan lolos fixture lokal, tetapi pemilik telah mengonfirmasi kartu sukses versi baru, login dan progres yang sama. Uji konfirmasi signup baru dan gate GDD lainnya masih terbuka. SPF publik sudah memuat Zoho dan DMARC ada dalam mode monitoring; hasil ini tidak membuktikan DKIM/alignment atau menjamin email tidak masuk spam. DNS tidak diubah.
