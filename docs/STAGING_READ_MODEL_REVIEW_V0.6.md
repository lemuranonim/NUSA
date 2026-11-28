# Kandidat pembacaan energi dan performa v0.6

Status 2 November 2026: **selesai diterapkan dan diuji; target performa GDD masih terbuka**. Pemilik menjawab “Setujui satu build dan update API” setelah meninjau paket/cakupan ini. Kandidat disiapkan selama E2E menunggu construction deadline; deployment aktif dipertahankan sepanjang E2E hingga completion/replay/audit lulus. Pelaksanaan berikutnya hanya mencakup satu build, image API dan pengukuran ulang, tanpa perluasan resource/akses atau migrasi/reset database.

## Perilaku yang diperbaiki

- `/v1/characters/me` sebelumnya membaca energi tersimpan, sedangkan halaman Life/Economy dapat memulihkannya melalui hook Activity saat autentikasi. Kandidat memproyeksikan energi berdasarkan waktu server agar pembacaan Character sendiri juga konsisten. Waktu kerja tetap dikecualikan, +5/menit saat istirahat, maksimum 100. Metode read model tidak menulis recovery atau memajukan timestamp tersimpan.
- `/v1/dashboard` hanya membaca profile/reputation yang dipakai respons, dengan bentuk JSON dan pemeriksaan akses sama.
- `/v1/economy` mengirim query independen dalam pgx Batch, mempertahankan snapshot repeatable-read/read-only, ownership, filter wilayah dan rollback saat error.

Rumus persist/read memakai helper SQL yang sama. Tidak ada perubahan ruleset/resep/schema, saldo, inventory, migrasi, seed atau pemindahan karakter. Field `energy_as_of` bersifat tambahan. Worker dan frontend tidak perlu diganti untuk menerima respons ini.

Batas HTTP: `economy.HTTP.session` masih memanggil Activity, termasuk pada GET yang memakai AuthenticateRequest. Hook dapat memperbarui metadata/energi turunan sebelum View. Kandidat tidak menghapus hook itu. Karena itu, jaminan tanpa-write berlaku pada proyeksi/metode View dan probe langsung SQL; bukan janji bahwa seluruh middleware GET hosted tidak menulis database. UI staging pada akun uji memang sudah menampilkan energi pulih 100 sebelum kandidat deployed; tidak ada bukti bug tombol kerja macet permanen pada UI aktif. Pemisahan presence/activity dari read path memerlukan review perilaku tersendiri.

## Paket konkret

| Item | Nilai |
| --- | --- |
| Source snapshot | `artifacts/staging-source-031fcb3d4ac21782` |
| Manifest source SHA256 | `031fcb3d4ac21782e4ce839e1a8f27ab32972dceaa478bc18257ceb35d0ac9ae` |
| Backend archive | `artifacts/staging-source-031fcb3d4ac21782/nusa-api-source.tar.gz` |
| Ukuran archive | 206.721 byte, 122 file backend |
| Archive SHA256 | `5b332c797b717c19d27680e2928e753f52f891df9d18219719880669d470792d` |
| Frontend | Snapshot lokal identik, 56 file; tidak perlu upload/build ulang |

Allowlist mencakup source API/test/migrasi lama, Dockerfile, Cloud Build config dan CA publik. Environment, password, checkpoint/akun E2E, database/save/backup, log, CLI auth dan artefak lain tidak masuk paket. Source diagnostic `cmd/read-profile` ikut tersimpan tetapi Dockerfile hanya membangun API/worker/migrate; diagnostic tidak dijalankan atau disalin ke runtime image sebagai binary.

Dibanding snapshot `9860a5b7951f2be5`, berubah: character/service, economy/queries, life/queries, life/service, life/work_test dan runtime/http. Tambahan: life/energy, tiga file test read/energy/batch, HTTP hosted journey contract test dan cmd/read-profile. Tidak ada file dihapus, migration berubah atau fitur endpoint publik baru.

## Bukti

- 69 test PostgreSQL tingkat atas lulus: `artifacts/v06-read-model-regression.log`; runtime-role boundary termasuk di dalamnya.
- Pengujian terarah setelah tambahan assertion exhaustion lulus: empat kontrak menghabiskan energi; read pada 4:59 istirahat menunjukkan 20 dan 5:00 menunjukkan 25, energi tersimpan tetap nol; command berikutnya mengonsumsi tepat pemulihan itu.
- Go vet, vet diagnostic baru, cross-build Linux API/worker, source pattern check dan probe PostgreSQL hosted read-only lulus. Tidak ada dependensi baru atau perubahan web.
- Probe langsung SQL: median dashboard 3.415→1.003 ms dan ekonomi 4.399→811 ms. Bukan bukti P95 HTTP hosted <500 ms. Rincian/batas: `docs/HOSTED_PERFORMANCE_FINDINGS_V0.6.md`.

## Tahap cloud setelah E2E

Target tetap `nusa-staging-hedaedike / 299028666737`, `europe-west1`. Sebelum eksekusi, cocokkan manifest/archive hash dan pastikan tidak ada runner E2E yang sedang melakukan mutasi.

1. Upload **hanya archive backend ini** ke Cloud Shell/bucket source privat NUSA yang sudah ada. Verifikasi SHA256 remote. Tidak mengulang provisioning fondasi.
2. Satu build dengan config yang ada, `nusa-build` yang sama, timeout 600 detik dan repository privat `nusa/game`. Simpan build ID dan image digest hasil sukses; jangan memakai tag yang belum diverifikasi sebagai runtime.
3. Catat konfigurasi/revision/traffic API saat itu. Update **image API saja** ke digest hasil build. Pertahankan SA `nusa-api`, secret reference `nusa-api-database-url:1`, TLS verify-full, origin kanonis, private IAM, min0/max1, CPU1/512Mi, concurrency20, timeout30 dan DB max6.
4. Jangan mengganti image worker, manual Job, Scheduler, frontend/Vercel/WIF, callbacks, grant SQL/IAM, secret payload/versi, paket layanan atau kontrol biaya.
5. Verifikasi readiness terotorisasi, direct anonymous403, JWT invalid401, identitas/ownership tiga fixture, energi pada GET dan audit nol selisih. Ukur ulang baseline GET yang sama tanpa mengklaim beban alpha representatif.

Rollback kode: arahkan traffic API ke revision kompatibel lama `nusa-api-staging-00002-mnp` (image `sha256:221d7a670e6847766d8a3dab6304d1ce815868075a8018f000f53e22bffb6f6b`). Tidak restore database atau membatalkan aktivitas pemain yang sudah commit.

Build baru dan penyimpanan image menambah pemakaian dalam target uji Rp50.000/bulan. Tidak ada cap/alert tersimpan sesuai pilihan pemilik; nominal total tagihan belum diverifikasi melalui dokumen ini. Region Vercel dan pertukaran WIF per request tidak berubah, sehingga hasil HTTP harus diukur kembali setelah kandidat diterapkan.

## Hasil eksekusi

Archive remote cocok SHA256 dan berisi 122 file. Uploader menyimpan nama unik `nusa-api-source.tar_(1).gz` di home; file lama 196.970 byte dipertahankan. Archive baru 206.721 byte disalin tanpa overwrite ke `/home/ludtanza/nusa-read-model-031fcb3d4ac21782`, diverifikasi hash-nya, lalu diekstrak di direktori baru. Penanda `build-intent` mencegah submission kedua saat kelanjutan sesi.

Satu build `c2ecce01-2f1d-4bf1-9ab4-090e74ecb3af` SUCCESS, create16:29:22Z/finish16:30:54Z (sekitar92detik), timeout600s. Image dipatok pada `sha256:9a77dd6d20c2725fcb0cee93263c90d0b3fdaca91621d15b4d16278aab33a717`. Tidak ada build kedua pada tahap ini.

API revision `nusa-api-staging-00003-rqm` Ready dengan traffic100%. Sebelum update, spec dibandingkan ulang untuk menolak drift dari revision lama. Sesudah update, seluruh template spec dibandingkan dengan mengabaikan image saja: command, env/secret reference, resources, concurrency, timeout, port dan startup probe sama. Service/revision scale dan private-invoker boundary sama; policy IAM identik, URL sama, image worker sama. Tidak ada upload secret payload, grant, perubahan frontend/worker/Scheduler, migrasi/seed atau kontrol biaya.

Tiga login uji mengembalikan karakter/wallet yang sama; energi Character/Dashboard/Life memiliki timestamp proyeksi valid. Operator403, produksi pemain lain404, missing/forged JWT401, direct API/worker anonim403. Inspector seluruh mismatch/outbox0. Pengukuran80 GET berhasil: P95 dashboard1.377→1.097ms dan ekonomi1.737→1.175ms; target<500ms belum tercapai. [Rincian performa](HOSTED_PERFORMANCE_FINDINGS_V0.6.md).

Audit sesudah rollout dan benchmark menunjukkan manfaat wilayah tetap46/60, satu completion, satu pembayaran labor350 dan satu refund38.375, escrow0 serta supply10.000.000 NUS. Due jobs/expired leases/terminal failures/kedua outbox0. Bukti: `artifacts/v06-read-model-cloud-execution.json`, `artifacts/v06-read-model-cloud-build-success.png`, `artifacts/v06-read-model-api-ready.png`. Tidak perlu mengulang build/deploy yang sudah berhasil untuk melanjutkan gate lain.
