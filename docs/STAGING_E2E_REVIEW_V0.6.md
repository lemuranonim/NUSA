# Review tiga akun uji dan E2E hosted v0.6

Status 2 November 2026: **pelaksanaan yang disetujui selesai, acceptance GDD masih memiliki gap**. Pemilik menjawab “Setujui tiga akun uji dan E2E”. Akun/karakter, upah/replay, produksi/perdagangan, koperasi/mandat, procurement, completion, manfaat dunia dan histori lulus. Proyek selesai otomatis 23:08:03 WIB, lag45,439 detik; biaya1.625, refund38.375 NUS, replay tanpa manfaat ganda, audit nol selisih. Hasil per tahap: `docs/HOSTED_E2E_EXECUTION_V0.6.md`. Lima pengujian client dan contract HTTP/PostgreSQL lokal lulus; default runner tetap hanya mencetak review tanpa jaringan.

## Identitas dan kredensial

Target tetap Supabase **hedaedikezigythywwsj** dan permainan **https://nusa-staging.vercel.app**. Buat hanya tiga pemain biasa melalui **Authentication → Users → Add user → Create new user**, dengan `Auto confirm user?` aktif untuk masing-masing akun. Formulir resmi menyatakan tidak mengirim email. Ini konfirmasi tiga akun uji melalui admin UI, bukan mematikan konfirmasi email global atau mengubah akun utama.

| Login uji (alamat sintetis, tidak untuk email) | Nama karakter | Domisili |
| --- | --- | --- |
| `nusa-e2e-a-20261102@example.invalid` | E2E Farmer 261102 | Sumberjati |
| `nusa-e2e-b-20261102@example.invalid` | E2E Neighbor 261102 | Sumberjati |
| `nusa-e2e-c-20261102@example.invalid` | E2E Member 261102 | Sumberjati |

Password acak berbeda, masing-masing lebih dari 32 karakter, sudah dibuat lokal oleh `scripts/prepare-e2e-accounts.ps1`. Password hanya disimpan dalam `.data/staging-e2e/accounts.json`, ACL folder/file untuk pengguna Windows aktif dan SYSTEM; tidak masuk source, bundle upload, chat atau artefak laporan. Saat akun dibuat, password awal dikirim hanya ke Supabase melalui formulir tersebut. Tidak mengganti password akun yang sudah ada, tidak membuat API key/service-role key/JSON key, dan tidak membaca token dashboard/browser.

Akun tetap ada setelah tes; tidak menghapus otomatis atau menjanjikan cleanup tanpa persetujuan. Pemain ini hanya mempunyai akses normal miliknya melalui JWT. Tidak mendapat hak SQL, operator, moderator atau pejabat. Kredensial yang bocor dapat memberi akses pada akun uji dan aset game miliknya.

## Transaksi yang akan diuji

Jalankan `node scripts/run-hosted-e2e.mjs --apply` setelah akun dan alur tes disetujui. Runner hanya menerima tiga email/nama di atas, memverifikasi identitas ke Supabase, dan memeriksa karakter/domisiIi sebelum mutasi. Akun utama tidak digunakan.

1. Buat tiga karakter melalui API pemain: starter masing-masing 2.000 NUS **ditransfer dari reserve yang ada**, bukan mencetak uang baru.
2. Pemain pertama bekerja satu kali pada NPC yang memiliki posisi; escrow/upah 50 NUS mengikuti aturan. Tunggu sekitar lima menit; periksa satu jurnal upah serta replay idempotency tanpa pembayaran ganda.
3. Buat satu bisnis GRAIN melalui biaya normal: modal 1.000 NUS dipindahkan ke bisnis dan biaya registrasi 100 NUS. Produksi satu batch, konsumsi WATER/labor/capacity sesuai resep, upah produksi 5 NUS, sekitar 20 menit.
4. Jual output GRAIN pada harga 1 NUS/unit melalui order book, dibeli pemain uji kedua. Periksa perpindahan barang, debit pembeli dan inventory penjual. Order memakai mekanisme publik biasa; stok/harga tidak dimanipulasi.
5. Buat satu koperasi, dua pemain join, founder menyetujui anggota; kontribusi 100 NUS dari wallet founder ke kas koperasi. Buat mandat `GOVERNANCE_PROPOSAL`, dua anggota memilih, anggota ketiga meneruskan proposal `MARKET_FACILITY`.
6. Tunggu proses pemerintah NPC yang sah, pembiayaan dari anggaran desa (ceiling alpha 40.000 NUS), material/kontrak dan labor 70/unit wage 350 NUS sesuai aturan proyek. Pemerintah dapat menolak/gagal jika syarat nyata tidak terpenuhi; runner tidak memaksa approval.
7. Tunggu construction deadline asli sekitar satu jam; periksa material diterima/dibayar, completion, histori dan public services bertambah sesuai efek proyek (5, maksimum 100). Buka dashboard/histori melalui identitas uji.

Seluruh perubahan game di atas persisten pada dunia staging yang sama, termasuk perdagangan dan fasilitas publik. Akun/karakter utama dipertahankan. Tidak ada migrasi, seed, saldo/stock injection, perubahan clock/due time, grant jabatan atau edit status melalui SQL. API, frontend, WIF, scheduler dan biaya cloud tidak dikonfigurasi ulang. Request dibatasi maksimal 100 per pemanggilan runner; tiap run berhenti pada deadline berikutnya, kemudian dilanjutkan dengan checkpoint yang sama. Tidak memasang automation baru.

## Checkpoint dan bukti

Intent command dan idempotency key disimpan sebelum request. Jika respons hilang setelah server commit, run berikut memakai key/payload yang sama; perubahan payload/identitas ditolak. Receipt hanya menyimpan field ID/status/angka/deadline yang dipilih, tanpa email/password/token. Lock lokal mencegah dua runner berjalan bersamaan. Jika proses crash dan lock tersisa, periksa proses sebelum menghapus lock lokal; jangan reset checkpoint atau dunia.

File privat `.data/staging-e2e/checkpoint.json`; laporan agregat `artifacts/v06-hosted-e2e-*.json`. Token berada di memori dan dikirim hanya ke Supabase Auth serta origin staging tetap; redirect ditolak. Session uji di-sign-out scope local pada akhir run; tidak sign-out akun utama/global. Error provider disanitasi.

Lima test client membuktikan penolakan akun utama/tujuan asing/path admin, kelanjutan setelah commit dengan respons hilang, penolakan perubahan payload, receipt/error tanpa secret, verifikasi identitas ke provider, serta default tanpa izin mutasi. `node --check` kedua modul dan dry-run juga lulus. Contract test `TestPostgresArchitectureHTTPGrainJourneyContract` lulus melalui HTTP/JWT dan PostgreSQL terisolasi: payload karakter/kerja, satu jurnal upah dan replay, GRAIN, jual-beli, koperasi, mandat/proposal, model baca procurement/completion, serta public services +5. Clock/JWKS untuk test ini adalah fixture lokal; tidak mengubah staging dan belum menjadi bukti login/transaksi hosted.

## Batas acceptance

GRAIN alpha memakai resource alami WATER/FARM_LAND/labor tanpa input barang inventory yang dibeli. Runner mencatat `not_implemented_resource_recipe` untuk bagian pembelian input GRAIN; tidak menyebut pembelian barang yang tidak dikonsumsi sebagai bukti. Full GDD/E2E tetap belum lengkap sampai celah ini dan verifikasi UI lintas gawai ditutup. Skenario tidak menyatakan selesai hanya karena akun/karakter atau koperasi terbentuk.

Referensi primer: [Supabase createUser](https://supabase.com/docs/reference/javascript/auth-admin-createuser), [batas SMTP bawaan](https://supabase.com/docs/guides/auth/auth-smtp). Pengujian ini memakai admin UI untuk provisioning, lalu login biasa; tidak memerlukan admin secret di runner.

Persetujuan pembuatan tiga akun, transmisi password awal ke proyek Supabase ini, dan transaksi E2E di atas **sudah diterima dan dilaksanakan**. Akun/karakter tetap ada sesuai cakupan, sesi runner/UI telah keluar local, dunia/akun utama dipertahankan. Deployment aktif tidak diubah selama tes. Belum ada klaim seluruh acceptance E2E/GDD lengkap karena gap input GRAIN dan gate lain yang disebutkan di atas.
