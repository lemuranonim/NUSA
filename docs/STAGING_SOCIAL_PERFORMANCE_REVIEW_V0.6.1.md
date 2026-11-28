# Respons tindakan pertemanan dan mengikuti

5 November 2026. Perbaikan sudah aktif pada API dan frontend staging. Permintaan pemilik: mempercepat respons Tambah teman/Ikuti yang terasa lama.

## Temuan dan perilaku baru

Sebelumnya tombol menunggu POST, refresh ekonomi/karakter global, pembacaan ekonomi ulang, seluruh komunitas, organisasi dan pesan secara berurutan. Event refresh juga memicu sejumlah pembacaan yang sama. GET komunitas mengevaluasi hak setiap ruang dengan beberapa kueri terpisah. Baseline hosted enam sampel per route: median komunitas 2.571 ms, ekonomi 482 ms dan life 763 ms. Baseline ini hanya GET, bukan pengukuran POST live.

Tindakan relasi kini menunggu konfirmasi server, menerapkan receipt yang dikonfirmasi, lalu memperbarui komunitas di latar. Tidak menyatakan pertemanan sebelum persetujuan penerima. Tombol menampilkan Menyimpan/Mengirim/Menerima selama POST; kegagalan tetap dilaporkan. Pending key dan retry/idempotency dipertahankan. Arah permintaan yang bersamaan diambil dari source_id/target_id pada receipt server, bukan ditebak dari pengirim klik.

Community tidak lagi memanggil GET ekonomi hanya untuk memeriksa identitas/CSRF yang sudah dimiliki provider; endpoint social tetap memvalidasi JWT/sesi dan origin seperti sebelumnya. Refresh komunitas tidak tumpang tindih; snapshot lama dibatalkan setelah command sukses. Polling chat/organisasi hanya aktif saat panel terkait dibuka.

Backend mempertahankan transaksi read-only/snapshot yang sama, menggabungkan pembacaan independen dalam pgx batch dan mengevaluasi seluruh akses ruang melalui satu kueri set. Aturan region, RT/RW, keanggotaan organisasi, DM, blokir dan suspension dipertahankan. Command tetap memakai world lock, autentikasi, origin, rate limit dan idempotency semula. Receipt friend-request mendapat dua field peserta tambahan; klien menangani receipt lama dengan refresh biasa.

## Bukti

- 77 tes regresi backend tingkat atas lulus, nol gagal: `artifacts/v061-social-regression.log`.
- Tes baru membandingkan daftar ruang dengan CanRead, termasuk outsider, DM, blokir, keanggotaan pending, perpindahan domisili dan suspension. Receipt incoming/replay diuji.
- Uji lokal dengan tambahan 80 ruang dan delay sintetis 5 ms per operasi klien: 264 operasi/1.507 ms menjadi 5 operasi/83 ms. Ini bukan jumlah paket jaringan atau latency produksi. `artifacts/v061-social-query-comparison.json`.
- 20 tes UI helper/Auth/Realtime, TypeScript, build produksi frontend dan Go vet lulus.
- Fixture memakai NusaProvider/CommunityDashboard aktual, POST sintetis sekitar 800 ms dan refresh latar 4.000 ms. UI berubah 17 ms setelah ack follow dan 15 ms setelah ack friend-request; tidak menunggu GET ekonomi/life. Snapshot lama dibatalkan dan pesan tidak dipoll di tab Relasi. Penolakan server tidak menampilkan sukses palsu. `artifacts/v061-social-ui-success.json`, `artifacts/v061-social-ui-error.json` serta screenshot sejenis.
- Hosted baseline read-only: `artifacts/v061-social-read-before-2026-11-04T17-38-30-821Z.json`. Tidak membuat follow/request/pesan pada akun utama atau akun uji hosted.

## Paket dan rollout

Source `466dd3b4f59990481e8fc6bf42692cf251aa8ad60920dfd618f2b17c8f43fc05`, `artifacts/staging-source-466dd3b4f5999048`. API 127 file, web 62 file. Empat delta backend dari paket aktif 5533: queries.go, relationships.go, read_performance_test.go dan Dockerfile.game. Dockerfile mengatur chmod CA publik di build stage memakai perintah biasa agar kompatibel dengan legacy builder; runtime tetap nonroot, CA 0444, verifikasi TLS tetap aktif.

Helper `artifacts/v061-social-cloud-rollout.py`, SHA256 `8777e63a38399f70c9bf2b7ab5b914e72a42c7165abb487d62dc01ee0cfbd996`, 33.936 byte. Payload terkompresi berisi empat file delta dan manifest hash seluruh 127 file; file lain hanya disalin dari source paket 5533 yang sudah berada di Cloud Shell dan diperiksa hash-nya. Tidak memasukkan .env, kredensial, save, log atau database. Cara ini menghindari upload arsip besar melalui browser yang sebelumnya lambat.

Target tetap `nusa-staging-hedaedike`, europe-west1, registry/source bucket privat dan SA build yang sudah ada. Preflight mewajibkan API masih `00006-jf2` Ready/100%, private IAM dan worker sesuai snapshot. Satu Cloud Build maksimal 600 detik, lalu update image API saja ke digest hasil SUCCESS. Setelah API Ready, deploy snapshot web ke Vercel nusa-staging/luksuri-reka, function dub1. Verifikasi ownership/invariant, Auth recovery, worker dan ulangi baseline GET yang sama.

Tidak ada schema/migrasi/seed, grant/IAM, secret, worker/scheduler, SMTP, karakter atau aturan ekonomi baru. Tidak mengubah min/max instance atau kontrol biaya. Build/image memakai pemakaian dalam target uji Rp50.000/bulan yang sudah dipilih; total tagihan terbaru belum diaudit. Rollback kode ke API `00006-jf2`/image sha256:50184be84098031b3ae42c838328c88839abbcc5e9a65670febc84c6b7a69a80 dan frontend `dpl_8wbKbZ4VUA3TfT8sY169uaxmz23w`; tidak memerlukan restore data.

Rencana/status mesin: `artifacts/v061-social-release-plan.json`. Jangan menjalankan ulang E2E aset/seed atau membuat pertemanan live untuk mengukur tanpa kebutuhan dan persetujuan pengujian yang sesuai.

## Hasil rilis dan pengukuran online

Satu Cloud Build `b4b94b67-7611-4233-ac90-07af397ef1fa` SUCCESS dalam 98 detik. Dockerfile biasa kompatibel dengan legacy builder; CA publik tetap 0444 dan runtime nonroot. Image digest `sha256:9e358956e651eda5afbd208f3d79d84f8015fce35a7bbbc8ef21f4eb1fa4c63e` aktif pada API `nusa-api-staging-00007-wzf`, Ready dengan 100% traffic. Helper memverifikasi field runtime, annotation, IAM, URL dan worker tetap sama. Tidak ada migrasi, seed atau secret baru. Bukti `artifacts/v061-social-cloud-execution.json` dan `artifacts/v061-social-build-success.png`.

Frontend `dpl_5XDxst8y7bTGMPMR847jeawjvvWq` Ready, alias `https://nusa-staging.vercel.app`, seluruh function yang diperlihatkan inspect berada di `dub1`. Log deploy/inspect: `artifacts/v061-social-vercel-deploy.log` dan `artifacts/v061-social-vercel-inspect.log`. Halaman komunitas live berhasil dirender tanpa sesi; screenshot `artifacts/v061-social-live-page.png` hanya membuktikan halaman publik, bukan klik pemain yang masuk.

Pengukuran operator sebelum/sesudah memakai tiga identitas uji yang sama, dua putaran, enam sampel per route. Semua 18 GET sesudah berhasil, tanpa command game:

| Route | Median sebelum | Median sesudah | P95 sebelum | P95 sesudah |
| --- | --- | --- | --- | --- |
| Social / komunitas | 2.571 ms | 488 ms | 2.658 ms | 801 ms |
| Economy | 482 ms | 456 ms | 921 ms | 699 ms |
| Life / karakter | 763 ms | 739 ms | 818 ms | 1.035 ms |

Median social turun sekitar 81%. Sampel kecil dan kondisi jaringan bukan eksperimen terkontrol; P95 enam sampel merupakan nilai maksimum. Ini pengukuran GET komunitas, bukan durasi POST atau total klik Tambah teman/Ikuti, dan belum menutup target semua read <500 ms atau representative load/soak. Perubahan UI setelah konfirmasi server diuji pada fixture komponen aktual dengan transport sintetis, seperti dicatat di atas. Tidak mengukur dengan membuat relasi pada akun utama.

Enam smoke check lulus setelah API aktif, termasuk invariant jurnal/saldo/inventory nol dan API/worker langsung tetap 403. Setelah frontend Ready, batas akses/progres tiga akun uji dan delapan probe recovery lulus. Audit worker menunjukkan tick 12, supply 10.000.000 NUS, due jobs/expired leases/terminal failure/kedua outbox nol; satu scheduled action pending belum jatuh tempo. Detail hasil di `artifacts/v061-social-release-plan.json` dan `artifacts/v061-social-performance-result.json`.
