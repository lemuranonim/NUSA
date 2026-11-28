# NUSA v0.6.1 — stabilisasi alpha

Dimulai 3 November 2026, melanjutkan dunia staging yang sama. Cakupan: performa jalur frontend/API, pengujian terukur, kesiapan email akun, pemantauan dan pemulihan data. Event/welfare lengkap, dashboard GM lengkap dan perluasan gameplay mengikuti backlog terpisah; pekerjaan ini tidak menyatakan seluruh GDD selesai.

| Pekerjaan | Status terbaru |
| --- | --- |
| Kurangi pertukaran WIF berulang dan ukur tahap proxy/upstream | Aktif pada frontend; 80/80 pembacaan benchmark memakai cache credential server, tanpa cache data pemain |
| Dekatkan function dengan backend/database | Frontend Ready di satu region `dub1`; image API v0.6.1 aktif, worker tetap |
| Uji privasi, pembatalan, expiry, kegagalan provider dan retry | 16 tes proxy, 16 Auth/Realtime, 6 tes runner lulus; batas akses hosted lulus |
| Benchmark hosted sesudah perubahan | Sesudah frontend dan backend: 80/80 GET sukses; P95 karakter 350 ms, dashboard 449 ms, ekonomi 589 ms, region 555 ms. Target seluruh read <500 ms belum ditutup |
| Pengujian beban/soak | 84/84 GET dengan 6 pembaca/3 identitas lulus ownership. P95 dashboard/ekonomi sekitar 2,1 detik; belum sertifikasi 50–100 pemain atau soak panjang |
| Backup/restore | Backup 11 schema game berhasil; restore ke DB lokal sementara lulus seluruh invariant dan DB uji dihapus. Auth/permission cloud dan backup off-device belum ditutup |
| Email NUSA | SMTP Zoho dan dua template ID aktif. Perbaikan recovery sudah dirilis: UI alamat tidak terdaftar lulus live, pemilik mengonfirmasi kartu sukses baru, login dan progres yang sama. Signup confirmation masih terbuka |
| Pemantauan operasional | Panel izin `operations.read` sudah ada; provisioning operator dan tujuan alert eksternal belum ditentukan |
| Kurangi lock saat pembacaan backend | Optimasi dari API `00004-gmw` tetap tersedia pada `00006-jf2`; regresi recovery terbaru 74 tes tingkat atas, vet, build dan verifikasi hosted lulus |
| Respons Tambah teman / Ikuti | Aktif pada API `00007-wzf` dan frontend `dpl_5XDxst8y7bTGMPMR847jeawjvvWq`; UI menunggu receipt saja, refresh latar, query social dibatch. Median GET social 2.571 → 488 ms pada enam sampel; 77 regresi backend dan 20 tes JS lulus |
| Pipeline Cloud Build legacy | Koreksi chmod CA di build stage berhasil: satu build `b4b94b67-7611-4233-ac90-07af397ef1fa` SUCCESS, runtime nonroot dan API Ready |

Karakter, aset, domisili, histori dan aturan kerja dipertahankan. Tidak menjalankan kembali seed atau alur E2E yang telah selesai. Tidak mengaktifkan kontrol biaya yang sebelumnya ditolak pemilik. Tidak memberi grant operator, membuat tujuan notifikasi, atau mengganti kata sandi pemain sebagai bagian otomatis pengujian.

## Dasar kandidat performa

Proxy aktif sebelumnya memanggil STS dan IAM generateIdToken untuk setiap request. Kandidat memakai cache per proses maksimal delapan entri, dua menit, margin kedaluwarsa 60 detik; key mencakup origin API, provider WIF, service account dan hash token workload persis. Token pemain serta data game tidak disimpan di cache. Exchange bersamaan untuk key yang sama dibagi, sementara abort satu request tidak membatalkan request lain. Penolakan 401/403 menghapus entri tanpa mengulang command.

Header `Server-Timing` mengukur invocation, upstream hingga header diterima, dan waktu proxy hingga respons dibentuk. Angka itu tidak mencakup seluruh transfer body, cold start sebelum handler, atau seluruh jaringan pemain. Data/identitas/credential tidak masuk ke header timing.

Penempatan function Eropa merupakan kandidat untuk mengurangi lintasan jaringan menuju API `europe-west1` dan Supabase Ireland. Hasilnya harus diukur, bukan diasumsikan memenuhi target P95 <500 ms.

## Hasil rilis frontend dan pengujian

Deployment `dpl_BxisjQZot7HPGzB6esXAeiPZURxm`, URL [staging NUSA](https://nusa-staging.vercel.app/id), Ready dengan function `dub1`. Paket frontend `a6882282890f2b995958f794f3a6dbe1172023451cfe6a98db92a2e1ae692934`, 61 file. Hanya frontend berubah; tidak ada build Cloud Build, image/API/worker, database, IAM, secret, scheduler atau kontrol biaya diubah pada tahap ini. Deployment frontend pembanding/rollback: `dpl_AMonVt9dGTEk1NkRqY6Nf8CB4t9r`.

Baseline berurutan sebelum/sesudah menggunakan tiga akun uji yang sama, 20 sampel per route:

| Route | P95 sebelum | Sesudah frontend | Sesudah backend |
| --- | --- | --- | --- |
| Character | 782 ms | 440 ms | 350 ms |
| Dashboard | 1.104 ms | 969 ms | 449 ms |
| Economy | 1.190 ms | 995 ms | 589 ms |
| Region | 769 ms | 667 ms | 555 ms |

Cache invocation hit 80/80 pada kedua run sesudah; median tahap invocation 0,2 ms/P95 0,3 ms. P95 upstream hingga respons header turun dari 547,2 ms sesudah frontend menjadi 237,6 ms sesudah backend pada gabungan route. Ini pengukuran jaringan operator dalam satu sesi, bukan eksperimen terkontrol penuh atau server-only latency. Dua route mencapai target pada sampel terakhir; keseluruhan acceptance belum terpenuhi.

Bukti: `artifacts/v06-hosted-e2e-read-baseline-2026-11-03T13-46-23-623Z.json`, run sesudah `13-53-19-747Z`, `artifacts/v061-hosted-concurrent-reads-2026-11-03T13-57-42-482Z.json`, smoke hosted `13-50-30-954Z` dan boundaries hosted `14-05-38-162Z`. Tes bersamaan bukan penggunaan 50–100 identitas; tidak membuat akun atau command aset baru. Semua sesi runner keluar dengan scope local.

Backup game privat 768.507 byte direstore dengan sukses: satu world, tick 7, 4 karakter, 93 jurnal, supply 10.000.000 NUS; mismatch jurnal/saldo/inventory semuanya nol. 375 entri permission/policy pada TOC tidak diterapkan dalam rehearsal lokal karena role cloud tidak diprovisioning ke cluster lokal. Seluruh schema/data/FK/trigger game direstore; permission produksi tetap pekerjaan tersendiri. Bukti `artifacts/v061-game-backup-2026-11-03T13-50-05-283Z.json`. Jalankan ulang secara sengaja dengan `node scripts/backup-staging-game.mjs --restore-check`; backup tidak dijadwalkan otomatis atau dikirim ke pihak lain.

Backend menambahkan pemeriksaan GET/HEAD tanpa lock world untuk profil yang lengkap; fallback repair tetap ada. 71 tes regresi tingkat atas lulus, termasuk read saat writer menahan lock world, suspension, repair, energi, uang dan runtime-role. Burst lokal 100 pemain/200 read P95 119 ms; angka ini tidak menggantikan hasil hosted. Satu build `71441e95-e482-4e41-a7e5-2efaffa10709` sukses dan API `00004-gmw` aktif dengan traffic 100%. Smoke enam pemeriksaan, batas akses tiga akun dan audit worker lulus. Sesudah backend, P95 upstream 237,6 ms dan dua route mencapai P95 <500 ms dalam sampel berurutan; ekonomi/region belum. Rincian source dan rollout: [review backend](STAGING_READ_ACTIVITY_REVIEW_V0.6.1.md).

## Yang masih membutuhkan kelanjutan

- Browser sudah diaktifkan pemilik dan rollout backend selesai. Runtime, IAM dan worker diverifikasi tetap sesuai snapshot sebelum pembaruan image; tidak ada reset/migrasi/seed.
- SMTP Zoho sudah diisi langsung oleh pemilik dan tersimpan. Pada 4 November, halaman SMTP baru menunjukkan aktif, host `smtp.zoho.com`, port `587`, nama pengirim NUSA dan tidak ada perubahan yang belum disimpan. Agen hanya membaca field nonrahasia. Pemilik kemudian melaporkan formulir terbuka dan email recovery masuk; ini bukti laporan pemilik, tanpa pembacaan inbox/header oleh agen. [Setup Zoho](SMTP_ZOHO_SETUP.md) mencatat hasilnya.
- Dua [template email](../deployments/supabase/email/README.md) Indonesia sudah dipasang dan subject/HTML cocok setelah halaman dibuka ulang. Bukti `artifacts/v061-email-execution.json` serta screenshot live konfirmasi/recovery. Pemilik melanjutkan uji tautan, password baru, login dan karakter yang sama; signup confirmation juga masih perlu bukti email nyata. Empat preview statis ID/EN tetap ada di `artifacts/email-preview`, dengan tautan fixture `example.invalid`; EN belum aktif otomatis.
- Tujuan backup off-device, penjadwalan/retensi, tujuan alert eksternal dan identitas operator belum dipilih/diaktifkan. Backup lokal ini tidak mencakup pemulihan akun Supabase Auth.
- Keputusan acceptance input GRAIN, uji browser fisik HP/PC, representative load/soak, Private Broadcast, event/welfare lengkap dan aktivasi GitHub CI tetap tercatat di status GDD.

Perbaikan recovery 4 November: state hasil sebelumnya hilang saat sign-out mengubah actor key pada provider. UI kini mempertahankan komponen recovery dan menampilkan kartu sukses; gameplay tetap menghapus state privat saat identitas berubah. Pengecekan email staging memakai fungsi boolean Auth terbatas, rate limit bersama dan tidak memanggil provider untuk email tidak terdaftar. 74 regresi, 16 tes Auth/Realtime, build dan tiga kasus UI fixture lulus. Perbaikan sudah dirilis; [review akses dan rilis](STAGING_AUTH_RECOVERY_REVIEW_V0.6.1.md) serta `artifacts/v061-recovery-release-plan.json` mencatat izin dan hasilnya.

Update rilis recovery: persetujuan pemilik diterima, fungsi `core.auth_email_registered(text)` diterapkan dan grant diverifikasi. Percobaan awal `00005-kcm` gagal startup karena CA publik tidak terbaca oleh nonroot; job Cloud Build tambahan gagal karena builder legacy menolak `COPY --chmod`. Paket koreksi yang sama akhirnya dibangun dengan Go 1.27.3/BuildKit di Cloud Shell, diverifikasi CA 0444/byte identik/nonroot, lalu dipublikasikan lewat HTTPS OCI tanpa job Cloud Build ketiga. API `00006-jf2` Ready/traffic 100% dan frontend `dpl_8wbKbZ4VUA3TfT8sY169uaxmz23w` Ready dengan function `dub1`. Runtime/IAM/worker tetap. [Review hasil](STAGING_AUTH_RECOVERY_CERT_REVIEW_V0.6.1.md) mencatat riwayat kegagalan dan hasil akhir secara terpisah; bukti aktif `artifacts/v061-recovery-cert-cloud-execution.json`.

Delapan probe recovery lulus: akun uji terdaftar diterima, alamat tidak terdaftar ditolak, panggilan keempat per email dibatasi 429, input invalid/origin asing/metode lain ditolak. Enam smoke check serta batas akses tiga akun lulus; jurnal, saldo dan inventory nol selisih. Audit worker menunjukkan tick 8, supply 10.000.000 NUS dan antrean/lease/failure/outbox nol. UI live menampilkan “Email ini belum terdaftar di NUSA” untuk alamat sintetis tanpa pengiriman email; screenshot `artifacts/v061-recovery-unknown-email-live.png`. Pemilik sudah mengonfirmasi kartu sukses setelah reset nyata, login dengan password baru dan progres tetap sama pada versi yang dirilis. Konfirmasi signup masih menunggu uji tersendiri. Pipeline Cloud Build legacy perlu disesuaikan sebelum dipakai kembali; rilis ini memakai jalur Cloud Shell yang telah diverifikasi.

Update 5 November: [optimasi relasi](STAGING_SOCIAL_PERFORMANCE_REVIEW_V0.6.1.md) sudah aktif pada API `00007-wzf` dan frontend `dpl_5XDxst8y7bTGMPMR847jeawjvvWq`. Satu Cloud Build legacy SUCCESS menutup masalah kompatibilitas Dockerfile yang disebut dalam riwayat recovery di atas. UI menerapkan hasil hanya setelah konfirmasi server, kemudian refresh komunitas di latar; pemuatan ekonomi/karakter/pesan/organisasi tidak lagi menahan tombol relasi. Query social mempertahankan aturan akses melalui pengujian parity. Median GET komunitas turun 2.571 → 488 ms (enam sampel; sekitar 81%), P95 2.658 → 801 ms. Angka ini bukan durasi POST/klik live atau sertifikasi beban. 77 regresi backend, 20 tes JS, build frontend dan pemeriksaan hosted lulus. Runtime/IAM/worker tetap; audit tick 12, supply 10.000.000 NUS, invariant nol selisih dan antrean jatuh tempo nol. Bukti `artifacts/v061-social-release-plan.json`.

**Status: perbaikan recovery dan respons relasi sudah aktif; pipeline Cloud Build legacy sudah berhasil dipakai. v0.6.1 belum seluruhnya selesai: konfirmasi signup, target performa menyeluruh, load/soak dan gate operasional/acceptance lain masih terbuka.**

Referensi: [Google Cloud Run service authentication dan cache expiry](https://docs.cloud.google.com/run/docs/authenticating/service-to-service), [Vercel region configuration](https://vercel.com/docs/functions/configuring-functions/region), [hasil performa sebelumnya](HOSTED_PERFORMANCE_FINDINGS_V0.6.md).
