# Review worker otomatis staging v0.6

Status 2 November 2026: **disetujui, diterapkan dan terverifikasi**. Pemilik menjawab “Setujui worker privat dan jadwal otomatis”. Layanan worker HTTP Ready, Scheduler Enabled; tiga invokasi otomatis berhasil. Rincian pelaksanaan di akhir dokumen.

Target tunggal **nusa-staging-hedaedike / 299028666737**, region **europe-west1**. Supabase tetap proyek `hedaedikezigythywwsj`; tidak ada migrasi, seed atau pemindahan save.

## Perubahan yang akan diterapkan

| Resource | Konfigurasi dan akses |
| --- | --- |
| Image | Build `c8c7c3f6-d374-4b9e-bbd7-798cc7eb2ef4` SUCCESS dalam sekitar 96 detik, memakai fondasi build lama. Source `9860a5b7951f2be50e832aef854febf773980adb86521ab327d796b3b594ef27`: 116 file API, checksum tiap file cocok; lima file worker berubah/ditambah. Digest immutable tercantum di bawah. |
| Cloud Run Service `nusa-worker-staging` | IAM wajib; HTTP `POST /run` menjalankan tiga jenis job secara sinkron. CPU 1, RAM 512 MiB, concurrency 1, timeout 120 detik, min 0/max 1 pada layanan dan revisi, request-based CPU, startup boost nonaktif. Startup probe hanya memeriksa koneksi. |
| Identitas runtime | SA lama `nusa-worker@...`; tetap memakai referensi `nusa-worker-database-url:1`. Tidak ada URI/password yang dibaca, disalin atau dirotasi. API dan Vercel tidak mendapat akses worker. |
| Identitas baru | `nusa-scheduler@nusa-staging-hedaedike.iam.gserviceaccount.com`, tanpa key, role proyek, akses database atau Secret Accessor. Mendapat **roles/run.invoker hanya pada layanan worker baru**. |
| Scheduler API | Aktifkan `cloudscheduler.googleapis.com`; service agent Google menggunakan role standar Cloud Scheduler service agent. Tidak memberikan role tersebut kepada akun lain. |
| Cloud Scheduler `nusa-worker-every-minute` | Cron `* * * * *`, `Etc/UTC`, POST JSON `{}` ke URL canonical worker `/run`; OIDC dari SA Scheduler dengan audience origin worker, deadline 120 detik, retry langsung 0. Jadwal dibuat terakhir setelah worker Ready dan policy cocok. |

Layanan hanya menerima objek JSON kosong, menolak Origin browser, serta tidak menerima identitas, jam, nama job atau parameter game. Kerja selesai sebelum respons, agar CPU request tetap tersedia. Mutex menolak overlap dan lease/idempotency PostgreSQL tetap mengendalikan kepemilikan serta pembayaran tepat sekali. Pemanggilan rutin dapat membayar pekerjaan yang jatuh tempo, menyelesaikan produksi/proyek yang sah, memproses tick dunia dan outbox staging. Ini perubahan game persisten sesuai deadline yang sudah ada.

API pemain, konfigurasi Supabase Auth, WIF Vercel dan frontend tidak diubah. Cloud Run Job lama tetap manual dan tidak dijadwalkan bersamaan. Private Broadcast tetap nonaktif.

## Biaya dan alasan penyesuaian arsitektur

Cloud Run Jobs memiliki minimum penagihan satu menit per eksekusi. Menjalankannya setiap menit sepanjang bulan akan menagih sedikitnya sekitar 43.200 menit instance sebelum free tier, startup dan retry. Karena itu staging menggunakan layanan worker HTTP terpisah dengan request-based billing: pekerjaan selesai di dalam request, instance minimum nol. Ini penyesuaian pola deployment GDD; domain scheduler, lease dan pemisahan API/worker tetap sama.

Anggaran uji Rp50.000/bulan tetap **target, bukan spend cap**. Biaya sebenarnya bergantung durasi request, startup, kuota gratis akun billing yang dibagi dengan proyek lain, log, storage dan kurs/pajak. Cloud Scheduler mengenakan harga per job, dengan kuota gratis yang juga berlaku per akun billing. Tidak menjanjikan biaya nol atau batas keras; kontrol biaya tetap ditunda sesuai pilihan pemilik.

Referensi: [Cloud Run pricing](https://cloud.google.com/run/pricing), [billing settings](https://docs.cloud.google.com/run/docs/configuring/billing-settings), [Scheduler pricing](https://cloud.google.com/scheduler/pricing), [HTTP target authentication](https://docs.cloud.google.com/scheduler/docs/http-target-auth).

## Validasi dan pemulihan

Lulus: empat unit test HTTP worker; `go vet` pada modul terkait; cross-build Linux amd64; PostgreSQL nyata untuk wage exactly-once, lease recovery/private outbox dan journey lintas domain. Database `nusa_test_*` terisolasi, bukan dunia pemain atau staging. Journey lama memakai FOOD; E2E hosted harus mencatat GRAIN sesuai GDD dan tetap berstatus belum lulus.

Skrip `deployments/cloud-run/prepare-scheduler.py` default hanya mencetak review. `--apply --image DIGEST` memverifikasi nomor proyek dan menolak target/SA/jadwal yang sudah ada. Tidak menimpa IAM/resource yang tidak dikenal. Deploy memakai `worker-http.yaml`, image immutable dari repository NUSA. Setelah deploy: periksa IAM anonim 403, worker Ready, minimal dua eksekusi otomatis, log/durasi serta audit ledger/inventory/outbox dan worker lag. Jika gagal berulang, pause jadwal untuk menghentikan pemanggilan baru; jangan restore/reset database pemain. Jadwal dapat di-resume setelah perbaikan, sementara durable jobs menyimpan bukti penyelesaian.

Perintah penghentian reversibel (hanya saat perlu):

```sh
gcloud scheduler jobs pause nusa-worker-every-minute --project=nusa-staging-hedaedike --location=europe-west1
```

## Image dan hash final untuk persetujuan

Image: `europe-west1-docker.pkg.dev/nusa-staging-hedaedike/nusa/game@sha256:9b6670d37f884f08238d83e460394c139ac9928e7c5021f7786172a6357ee967`.

| File | SHA256 |
| --- | --- |
| `artifacts/v06-cloud-run-worker-http.review.yaml` | `cea9f514300afcc3516f13bedfadcc10f791395ae2bc8c7c7d478d31eb379002` |
| `deployments/cloud-run/worker-http.yaml` | `b5c3be4e1bb4d3a547b299a4b33ba4d69c0f7a90c50961e78b9c23d860cf8b54` |
| `deployments/cloud-run/prepare-scheduler.py` | `2d62d15fa952e1175cb34130fdab3b747637227def0f198e98e44b26d060e3e6` |

Persiapan/build sebelumnya tidak menerapkan grant atau jadwal. Bukti tahap persiapan: `artifacts/v06-worker-http-preparation.json`, `artifacts/v06-worker-http-build-success-observed.txt` dan `artifacts/v06-worker-http-build-success.png`.

## Hasil aktivasi setelah persetujuan

Skrip dan template remote cocok dengan hash review. API Scheduler diaktifkan, SA `nusa-scheduler` dibuat, worker `nusa-worker-staging-00001-6x5` Ready pada `2026-11-02T11:18:16.673478Z` (18:18 waktu Asia/Bangkok). URL canonical `https://nusa-worker-staging-7cslwwrqeq-ew.a.run.app`; policy invocation tepat satu SA Scheduler, tanpa binding publik. Scheduler SA tidak memiliki role proyek atau user-managed key. Secret versi 1 dipakai melalui referensi, tanpa upload password baru.

Jadwal `nusa-worker-every-minute` Enabled dengan OIDC audience origin worker, POST `{}`, setiap menit UTC. Tiga invokasi otomatis teramati pada 18:21, 18:22 dan 18:23 Asia/Bangkok: HTTP 200, durasi handler 25.414/2.118/1.822 detik. Tidak memakai Force run atau pemanggilan POST manual untuk bukti ini. Akses worker anonim 403; endpoint karakter/operasi tanpa sesi 401.

Audit baca-saja sesudah dua invokasi: tick 1 → 2; dua scheduled actions lama selesai; due jobs/oldest lag/expired leases/terminal failures nol, outbox core/ekonomi nol, supply tetap 10.000.000 NUS. Audit BFF hosted menunjukkan journal/balance/inventory mismatch nol. Ini bukti aktivasi dasar, bukan full E2E, P95 atau soak. API/Job manual/frontend tetap pada deployment sebelumnya; private Broadcast tetap false, tanpa migrasi/seed/reset atau kontrol biaya baru.

Bukti final: `artifacts/v06-scheduler-cloud-execution.json`, `artifacts/v06-scheduler-worker-runs-observed.txt`, `artifacts/v06-scheduler-iam-and-runs-observed.txt`, `artifacts/v06-scheduler-active.png`. Helper `scripts/audit-staging-worker.mjs` hanya membaca agregat melalui login worker dengan TLS terverifikasi dan transaksi READ ONLY; `scripts/check-hosted-worker.mjs` membaca invariant dan menguji penolakan auth melalui jalur hosted.
