# Kandidat backend v0.6.1 — pembacaan aktivitas

3 November 2026. Source `32f58dfa23b537e3e89f1f040dc01b6481b6800d2ca4fd4f82a33837bfb8da5b`, paket API 123 file pada `artifacts/staging-source-32f58dfa23b537e3/api`, sudah dibangun dan aktif sebagai API revision `nusa-api-staging-00004-gmw`. Frontend v0.6.1 tetap deployment `dpl_BxisjQZot7HPGzB6esXAeiPZURxm`.

## Perubahan

Pembacaan dashboard/ekonomi/life sebelumnya memanggil hook Activity yang membuka transaksi profil sosial dan energi serta mengunci world. Kandidat menambahkan hook pembacaan dengan pemeriksaan eligibility/profil yang segar melalui SELECT. Karakter yang sudah lengkap tidak menjalankan transaksi inisialisasi profil saat GET/HEAD. Energi tetap diproyeksikan menurut waktu server, termasuk jeda selama bekerja; command tetap menggunakan hook Activity dan pemulihan persisten yang sama.

Profil yang belum lengkap memakai jalur repair lama. Citizen yang suspended tetap ditolak, tanpa private wallet. Karena fallback repair tetap tersedia, perubahan ini tidak menyatakan semua GET mutlak bebas write pada semua kondisi. Tidak ada cache identitas/izin pemain atau respons pribadi pada backend.

Tiga tes PostgreSQL terisolasi telah lulus: kontrak energi, pembacaan dashboard/ekonomi/life saat writer menahan lock world (profil tersimpan tetap identik), serta repair profil dan penolakan citizen suspended. Regresi lengkap lulus 71 tes tingkat atas (68 PostgreSQL dan 3 unit), nol gagal; log `artifacts/v061-read-activity-regression.log`. Vet, build Linux API dan compile worker juga lulus. Burst lokal 100 pemain/200 read P95 119 ms, bukan bukti latency/capacity hosted.

Archive `artifacts/staging-source-32f58dfa23b537e3/nusa-api-source.tar.gz` berukuran 207.910 byte, SHA256 `d580429c70eb2bc6f7d4749a95091049348753064637b211881d21a1928abd7f`. Binary Linux API lokal SHA256 `d94ff1deea79e9570c7be7374b6eda9dd30b4fc755f92ea5f365afeca8564f7f`; image cloud tetap harus dibangun dan dipatok pada digest hasil build.

## Rencana rollout yang konkret

1. Gunakan proyek `nusa-staging-hedaedike`, region `europe-west1`, bucket/repository privat serta build service account NUSA yang sudah ada.
2. Unggah hanya paket API allowlist tanpa `.env`, dump, file akun uji, tooling, atau credential; satu build dengan batas 600 detik.
3. Update hanya image service `nusa-api-staging`. Pertahankan service account, Secret Manager reference, env, origins, resources, concurrency, timeout, skala 0–1, private IAM dan URL yang ada. Worker/scheduler/frontend tidak diubah oleh tahap ini.
4. Verifikasi revision Ready/traffic, batas Auth/ownership/energi, audit aggregate serta baseline baca yang sama. Target performa belum dapat ditutup dari bukti lokal saja.
5. Bila perlu rollback kode, gunakan image/revision `00003-rqm` yang kompatibel. Restore database bukan langkah rollback kode.

Tidak ada migrasi, seed, reset, aturan/resep baru, provisioning akun/izin operator, secret upload, grant IAM baru, atau perubahan kontrol biaya. Build/image memakai sumber daya cloud sesuai pemakaian; target anggaran uji pemilik tetap Rp50.000/bulan tanpa cap, dan total tagihan belum diaudit.

## Hasil rollout dan verifikasi hosted

Browser diaktifkan kembali oleh pemilik. Archive diunggah sebagai `nusa-api-source.tar_(2).gz`; SHA256 cocok, 123 file aman diperiksa di `/home/ludtanza/nusa-read-activity-32f58dfa23b537e3/source`. Snapshot konfigurasi API/worker/IAM sebelum rollout disimpan privat di direktori tersebut. Helper `artifacts/v061-cloud-rollout.py` memverifikasi source dan menggunakan penanda intent untuk mencegah submission/update ganda.

Satu Cloud Build `71441e95-e482-4e41-a7e5-2efaffa10709` sukses, mulai `2026-11-03T15:04:09.837858906Z`, selesai `15:06:04.414565Z`, timeout 600 detik. Image dipatok pada digest `sha256:f2c93e970e5624341c9d60d6a0ed62aeb24b5602e4c3c68145f2cdc50d20d704`.

API revision `nusa-api-staging-00004-gmw` Ready dan menerima 100% traffic. Perbandingan otomatis sebelum/sesudah membuktikan spesifikasi runtime selain image, anotasi runtime, URL, IAM API dan spesifikasi worker tetap sama. Tidak ada migrasi/seed, transmisi payload secret atau penyimpanan kontrol biaya. Bukti: `artifacts/v061-api-rollout-cloud.png`, `artifacts/v061-api-rollout-execution.json`.

Enam pemeriksaan smoke dan batas akses tiga akun uji lulus. Identitas karakter, wallet sendiri, kontrak energi dan penolakan akses produksi pemain lain tetap benar. Audit worker pukul `15:15:25Z` menunjukkan due jobs, expired leases, terminal failures dan outbox tertunda semuanya nol; supply tetap 10.000.000 NUS game.

Baseline sesudah backend: 80/80 GET berhasil, 20 per route, tiga akun uji; P95 character 350 ms, dashboard 449 ms, economy 589 ms, region 555 ms. Cache invocation hit 80/80; P95 upstream 237,6 ms. Target semua route <500 ms belum tercapai. Ini uji berurutan dari satu jaringan operator, belum bukti beban 50–100 pemain atau soak. Bukti baseline `artifacts/v06-hosted-e2e-read-baseline-2026-11-03T15-13-45-602Z.json`, smoke `15-12-53-358Z`, boundaries `15-12-53-784Z`, worker audit `15-15-25-572726+00-00`.
