# Review fondasi build cloud NUSA

Target tunggal: **nusa-staging-hedaedike / 299028666737**, region **europe-west1**. Region ini dipilih mendekati Supabase Ireland; bukan pemindahan database. Resource Kroscek tidak disentuh.

Sesi Cloud Shell sudah diotorisasi khusus oleh pemilik. Pemeriksaan read-only melalui `gcloud projects describe` membuktikan ID/nomor proyek tersebut.

Operasi fondasi yang siap ditinjau: `deployments/cloud-run/prepare-staging.sh --apply-foundation`. Skrip memverifikasi nomor proyek dan berhenti bila suatu perintah gagal. Skrip ini untuk provisioning pertama; jangan mengulang buta jika sebagian resource telah dibuat.

| Resource/penerima baru | Akses |
| --- | --- |
| API Google Run, Build, Artifact Registry, Secret Manager, IAM Credentials, STS | Mengaktifkan layanan yang diperlukan; service agent standar Google dapat dibuat oleh platform |
| `nusa-build@...`, `nusa-api@...`, `nusa-worker@...` | Service account tanpa JSON key; API/worker belum mendapat grant secret pada tahap ini |
| Repository Docker `nusa`, europe-west1 | Source hasil build NUSA disimpan privat |
| Bucket `gs://nusa-staging-hedaedike-source` | Bucket source privat, uniform access dan public access prevention |
| `nusa-build@nusa-staging-hedaedike.iam.gserviceaccount.com` | Object Viewer hanya pada bucket source, Artifact Registry Writer hanya pada repository `nusa`, Log Writer dan Service Usage Consumer hanya pada proyek NUSA |

Build SA tidak mendapat Editor/Owner, akses database/secret, atau akses proyek lain. Izin menulis image berarti identitas ini dapat memengaruhi calon binary deployment; image harus ditinjau dan digest dipatok sebelum runtime dijalankan.

Paket backend lokal: `artifacts/staging-source-713b0657b00cce8f/nusa-api-source.tar.gz`, 196.970 byte, SHA256 **40326FFC3B44B2DB5562760C122D45C732A950180B628C0DDD557C8F0D44D731**. Snapshot mencakup 112 file source Go/migrasi/seed, Dockerfile, konfigurasi Cloud Build dan CA publik. Manifest source SHA256 **713b0657b00cce8fda27a1089fc04f004b1e48404b99044b3dfcef463fe0d41e** mencakup paket API dan web. Tidak ada environment, database/save, backup, log, password, service-role key atau JSON key.

Transfer yang direncanakan: source backend dan skrip fondasi ke Cloud Shell akun pemilik, lalu Cloud Build/bucket source/Artifact Registry proyek NUSA. Build memakai `deployments/cloud-run/cloudbuild.yaml`, satu image, batas 600 detik, log Cloud Logging. Source frontend tetap lokal pada tahap ini. Upload bukan publikasi source publik.

Biaya: anggaran uji pemilik Rp50.000/bulan, tanpa cap/alert tersimpan sesuai pilihannya. Tahap ini membuat resource penyimpanan dan menjalankan satu build; biaya build, log dan penyimpanan tetap mengikuti pemakaian. Tidak ada layanan always-on, scheduler, API publik atau worker berulang.

Belum termasuk: pemindahan URI runtime ke Secret Manager, pemberian secret accessor API/worker, deployment Cloud Run privat, WIF/Vercel invoker, login CLI Vercel, upload/deployment frontend atau redirect Auth staging. Langkah-langkah itu akan ditinjau terpisah saat target dan penerima konkretnya tersedia.

## Hasil pelaksanaan, 2 November 2026

Pemilik menyetujui **Setujui fondasi dan satu build NUSA**. Kedua file ditransfer melalui pemilih file Cloud Shell; SHA256 di server cocok dengan nilai di atas. `bash -n` lulus sebelum skrip dijalankan. Skrip mencapai penanda sukses setelah membuat resource/grant yang tercantum.

Satu Cloud Build **b38f8fff-e9bf-47ae-af83-bdfd986c584e** berhasil, durasi total **93 detik**, batas 600 detik, memakai `nusa-build` dan satu langkah Docker. API, worker dan migrator dikompilasi di dalam build image non-root. Image tersimpan di repository privat:

`europe-west1-docker.pkg.dev/nusa-staging-hedaedike/nusa/game@sha256:221d7a670e6847766d8a3dab6304d1ce815868075a8018f000f53e22bffb6f6b`

[Detail build resmi](https://console.cloud.google.com/cloud-build/builds;region=europe-west1/b38f8fff-e9bf-47ae-af83-bdfd986c584e?project=nusa-staging-hedaedike) · [Bukti layar](../artifacts/v06-cloud-build-success.png) · [Catatan eksekusi](../artifacts/v06-cloud-build-execution.json).

Tidak ada build kedua, URI runtime/password yang dikirim, runtime deployment, invoker publik, scheduler atau kontrol biaya yang disimpan. Source web tetap lokal. Build image yang berhasil belum membuktikan layanan hosted berjalan atau pengujian end-to-end hosted lulus.
