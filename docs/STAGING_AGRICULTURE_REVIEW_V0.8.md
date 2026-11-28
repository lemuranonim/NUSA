# Rilis staging Agriculture Core v0.8

Kandidat `518ca059cc538be36da9e1be51b0df4f69ad30b395332035b7b4fd1bda1a351b`, direktori `artifacts/staging-source-518ca059cc538be3`. API 133 file dan web 66 file. Parameter serta kontrak fitur tercatat dalam [spesifikasi pertanian](AGRICULTURE_V0.8.md).

Pada pemeriksaan UI ditemukan perkiraan hasil baru terlihat ketika panen siap. Koreksi frontend `f8cd606b2ab70882c62184180cfc36bfee67c0711cc08d1675efe5ba8b10c28e` menambahkan perkiraan hasil selama pertumbuhan dalam kedua bahasa. Perbandingan manifest memastikan hanya `agriculture-dashboard.tsx` berubah dan seluruh 133 file API identik. Build lokal serta Vercel lulus; koreksi ini memakai rilis frontend tambahan tanpa Cloud Build/update API tambahan.

## Validasi kandidat

81 tes backend tingkat atas lulus, termasuk integritas panen/pasar, rollback biaya, concurrency, masa sewa, kapasitas bersama dan batas HTTP/JWT. 36 tes Auth/Realtime/proxy/relasi, Go vet, TypeScript serta build produksi frontend lulus. Log berada di `artifacts/v08-farm-regression.log`, `artifacts/v08-farm-js-tests.log` dan `artifacts/v08-farm-web-build.log`.

Browser Use sempat nonaktif pada pemeriksaan awal. Pada 9 November 2026 akses berhasil diverifikasi dan rilis dilanjutkan. Pengujian viewport ponsel memakai 390 × 844, desktop 1280 × 900, dengan Indonesia/Inggris. Ini pemeriksaan browser dengan ukuran layar berbeda; pengujian perangkat fisik tetap merupakan gate tersendiri.

## Migrasi database staging

Target tetap Supabase NUSA `hedaedikezigythywwsj`. Migrasi tambahan `010_agriculture_core.sql` membuat empat tabel dalam schema life, trigger/bukti immutable, constraint, index dan satu ruleset. SQL SHA256 `d7669a76a56a3d72e55ceb2eda59c25fd5b4762b1573a511e0313a8a29045980`; checksum kompatibel Repository.Migrate `8a68fe2e5f05badcba489f64b6e3995c9e9270d06c4217c9c389828684e2d5da`.

Kelompok runtime API/worker yang tersedia memperoleh akses tabel baru dalam cakupan schema game yang sama. RLS aktif dan akses langsung anon/authenticated dicabut. Otorisasi pemilik tetap berada di API. Akun Supabase Auth serta fungsi recovery memakai konfigurasi yang tersedia.

`scripts/apply-staging-agriculture.mjs --check` memverifikasi seluruh sembilan checksum lama, keanggotaan runtime, keberadaan schema dan invariant. Pemeriksaan staging lulus dengan empat karakter, tick 23, supply 10.000.000 NUS dan mismatch nol. Rencana beku tersimpan pada `artifacts/v08-agriculture-database-plan.json`.

Backup privat baru berhasil direstore ke database lokal sementara dengan invariant nol. Database rehearsal sudah dibersihkan. Bukti `artifacts/v061-game-backup-2026-11-07T16-53-39-131Z.json`. Pemulihan permission cloud dan Supabase Auth mengikuti cakupan operasional tersendiri.

`--apply` mewajibkan source yang sama dengan rencana, backup terbaru yang terverifikasi, serta history migrasi yang sesuai. Seluruh DDL dan pencatatan checksum dilakukan dalam satu transaksi. Snapshot jumlah karakter/actor/jurnal/movement, tick, supply dan invariant dibandingkan sebelum/sesudah di dalam transaksi. Runtime initializer dan seed dunia tidak dipanggil. Hasil disimpan pada `artifacts/v08-agriculture-database-execution.json`.

## Build dan deployment

Setelah database siap, satu Cloud Build maksimal 600 detik di `nusa-staging-hedaedike` membangun image melalui bucket, repository dan service account NUSA yang tersedia. Paket backend diperiksa hash-nya terhadap manifest. API diperbarui melalui image digest SUCCESS, min 0/max 1 dan runtime yang tersedia. Pertumbuhan tanaman memakai timestamp dan panen pemain, sehingga worker/Scheduler memakai deployment yang tersedia.

Frontend baru dirilis ke proyek Vercel `nusa-staging` pada team `luksuri-reka` setelah API Ready. Function tetap menggunakan konfigurasi region `dub1`. Domain pemain tetap `https://nusa-staging.vercel.app`.

Hasil aktual 9 November: satu build `f105dd93-962e-4083-9565-9dd101cb9462` SUCCESS, mulai 09:56:17 UTC dan selesai 09:57:56 UTC, menghasilkan digest `sha256:512d866d40976fb401d791bbb2fde54995fa6e85fe8ca1dbb352fefd9d344562`. API `nusa-api-staging-00008-vpj` Ready dengan 100% traffic. Helper membandingkan konfigurasi runtime, annotation, IAM dan worker sebelum/sesudah; seluruh pemeriksaan lulus. Bukti `artifacts/v08-agriculture-cloud-execution.json`.

Frontend akhir `dpl_ENnU2KK1qgBuRw9XfNcL6RpVJfPP`, URL `https://nusa-staging-mn416227i-luksuri-reka.vercel.app`, Ready pada alias kanonis. Hasil inspect menunjukkan fungsi `dub1`. Log final `artifacts/v08-agriculture-yield-vercel-deploy.log` dan `artifacts/v08-agriculture-yield-vercel-inspect.log`.

Tagihan build/image mengikuti pemakaian dalam target uji Rp50.000/bulan yang dipilih pemilik. Total tagihan terbaru memerlukan pembacaan billing. Kontrol biaya mengikuti keputusan pemilik yang sudah tercatat.

## Verifikasi online dan pemulihan kode

Jalankan pemeriksaan health/invariant, batas identitas tiga akun uji dan pembacaan farm sebelum alur mutasi baru. Pengujian pertanian memakai akun uji yang tersedia dengan checkpoint/idempotency dan deadline 300 detik asli. Verifikasi bahwa lease, input, hasil, XP dan transaksi pasar terbentuk sekali. Pertemanan, koperasi/proyek lama dan seed E2E sebelumnya memakai hasil pengujian yang tercatat.

`scripts/hosted-farm-e2e.mjs` menyediakan fase `--prepare`, `--harvest` dan `--verify`. Runner memakai tiga identitas uji yang tersedia serta checkpoint pertanian terpisah, menyimpan intent dan payload sebelum mutasi, dan memakai ulang key/receipt saat dilanjutkan. Fase panen menunggu deadline asli dan menguji penjualan hasil serta penolakan akses petak pemain lain. Sisa order permintaan yang dibuat oleh tes dibatalkan melalui API pemilik order. Runner menolak berjalan sebelum catatan rilis menyatakan API dan frontend baru siap.

Ketiga fase hosted sudah lulus, termasuk verifikasi dengan login baru. Akun uji pertama menyewa satu petak 30 NUS, membeli satu benih, menanam dan menunggu deadline asli `2026-11-09T10:06:48.950491538Z`. Panen menghasilkan 3 GRAIN dan 15 XP tepat sekali, seluruh hasil terjual melalui pasar, dan akses petak oleh akun uji lain ditolak 404. Semua invariant nol selisih. Bukti `artifacts/v08-hosted-farm-e2e.json`; checkpoint privat pertanian terpisah dari E2E koperasi lama.

Pengujian tombol UI memakai akun uji ketiga. Kondisi awal 0 petak, 2.000 NUS, 0 GRAIN dan 0 XP. Pergantian akun membersihkan tampilan petak sebelumnya. Sewa, beli satu gabah pada harga 13 NUS, dan tanam berhasil; saldo 1.957 NUS, input benih habis dan energi menjadi 95. Tanaman serta deadline asli bertahan setelah muat ulang. Tombol panen UI menjadi aktif setelah deadline `2026-11-09T10:14:49.511838+00:00`; panen berhasil menghasilkan 3 GRAIN/+15 XP dan petak siap ditanami kembali. Muat ulang mempertahankan hasil, XP dan saldo 1.957 NUS. Tidak ada tombol klaim panen lama. Saat tidak ada penawaran beli, jual langsung dinonaktifkan dan tautan pasar tersedia. Bukti `artifacts/v08-agriculture-ui-check.json` serta screenshot pada artifacts. Dua petak/histori uji tetap persisten pada identitas uji; karakter utama tidak dipakai. Sesi browser kedua akun uji sudah ditutup dan override viewport dibersihkan.

Pemeriksaan hosted setelah migrasi lulus pada 7 November 2026 17:07 UTC (8 November di zona pemilik). Inspector menunjukkan nol selisih jurnal, saldo dan inventory; akses pemain anonim/palsu ditolak dan endpoint readiness worker tetap privat. Audit database worker menunjukkan nol pekerjaan jatuh tempo, lease kedaluwarsa, kegagalan terminal maupun outbox tertunda. Ini memverifikasi kompatibilitas migrasi dengan layanan yang tersedia, sementara penerimaan fitur pertanian menunggu rilis baru.

Pemeriksaan akhir rilis pada 9 November 10:17 UTC juga lulus: inspector nol selisih jurnal/saldo/inventory, pending outbox nol, identitas anonim/palsu ditolak 401 dan readiness tetap IAM-private 403. Audit worker pukul 10:13 UTC mencatat nol due/expired/failed jobs, outbox kosong dan supply 10.000.000 NUS.

Backup tambahan sempat ditolak oleh automatic approval review karena izin penyalinan seluruh data privat 11 schema game belum dinyatakan eksplisit. Sesudah pemilik menjawab **Setujui backup game lokal dan uji restore**, perintah yang sama dijalankan kembali dalam cakupan yang disetujui dan berhasil. Penolakan awal tidak dilewati dengan perintah alternatif.

Backup terbaru `.data/staging-backups/nusa-game-2026-11-09T12-28-00-215Z.dump` berukuran 1.834.873 byte dengan SHA256 `0413a836fbb40a1889d62c9a4bf148344078622a72774e56629e71d09b17a1dc`. Sumber diakses read-only. Restore ke database lokal baru berhasil: satu dunia, tick 31, empat karakter, 468 jurnal, supply 10.000.000 NUS dan seluruh mismatch nol. Database sementara sudah dihapus. Metadata arsip memastikan entri TABLE DATA untuk `life.farm_rulesets`, `life.farm_plots`, `life.farm_leases` dan `life.crop_cycles`; hash setelah pemeriksaan cocok. Bukti `artifacts/v061-game-backup-2026-11-09T12-28-00-215Z.json` dan `artifacts/v08-agriculture-backup-verification.json`.

Backup disimpan privat secara lokal, tidak terenkripsi dan bukan salinan off-device. Schema Supabase Auth dikecualikan. Rehearsal lokal menghilangkan 387 entri policy/RLS/ACL yang merujuk role cloud; pemulihan izin runtime cloud dan Auth tidak disertifikasi oleh pemeriksaan ini. Staging tidak direstore atau diubah oleh prosedur backup.

Rollback frontend ke `dpl_5XDxst8y7bTGMPMR847jeawjvvWq` dapat mempertahankan API baru dan histori pertanian. Sesudah pemain memperoleh hak kelola, API harus tetap menghitung reservasi lahan ketika memulai produksi usaha. Pemulihan backend menggunakan perbaikan maju yang menjaga pemeriksaan ini. Penghapusan tabel atau pengembalian API lama memerlukan penilaian data dan kapasitas terlebih dahulu.

Status akhir ditulis pada `artifacts/v08-agriculture-execution.json`. Catatan kesiapan lokal dan deployment aktif harus mengikuti bukti aktual.
