# Koreksi packaging sertifikat publik untuk rilis recovery

4 November 2026. **Rilis selesai:** API `nusa-api-staging-00006-jf2` Ready/traffic 100% dan frontend `dpl_8wbKbZ4VUA3TfT8sY169uaxmz23w` Ready di `https://nusa-staging.vercel.app`, function `dub1`. Image dipatok ke `sha256:50184be84098031b3ae42c838328c88839abbcc5e9a65670febc84c6b7a69a80`. Runtime, IAM dan worker tetap sesuai snapshot. Delapan probe recovery, enam smoke check, batas akses tiga akun dan audit worker lulus; UI live menampilkan penolakan email tidak terdaftar. Pemilik sudah mengonfirmasi kartu sukses setelah reset nyata, login dan progres yang sama.

Riwayat kegagalan awal: build `d17695ea-9fe5-4601-9907-4b59cb84a154` SUCCESS, tetapi kandidat `00005-kcm` gagal startup dengan pesan `invalid PostgreSQL configuration`. Pada tahap itu traffic tetap pada `00004-gmw` dan frontend belum berubah. Riwayat ini dipertahankan agar kegagalan tidak tercatat sebagai rollout sukses.

Paket di Cloud Shell mengekstrak seluruh file dengan mode 0600. Sertifikat CA publik juga menjadi 0600; Dockerfile sebelumnya menyalinnya tanpa menetapkan mode baca untuk pengguna nonroot. Ini menjelaskan kegagalan parsing konfigurasi PostgreSQL saat membaca `sslrootcert`. Mode source 0600 sudah diamati langsung. Inspeksi filesystem image melalui pull dibatasi 60 detik dan timeout, sehingga mode image belum diamati langsung.

## Paket koreksi konkret

- Source `5533ab4aaf8eec88c82a6fd7f2f6278ff83869627ca2e852515622dfdf899598`, direktori `artifacts/staging-source-5533ab4aaf8eec88`.
- Satu-satunya perubahan source dibanding paket yang disetujui: `deployments/docker/Dockerfile.game` memakai `COPY --chmod=0444` untuk sertifikat CA publik. Sertifikat bukan private key. Verifikasi TLS tetap aktif; credential tidak diubah.
- Seluruh 61 file frontend identik dengan paket `66a59cdebbf1590d`; 126 file API identik kecuali Dockerfile. Tes aplikasi sebelumnya tetap relevan karena kode aplikasi/dependency tidak berubah. Build baru akan memvalidasi Dockerfile dan startup di Cloud Run.
- Archive SHA256 `43921c3b3ef1d227e657a74750c571df820647e3511b571722986d615d0611f3`, 215837 byte.
- Helper `artifacts/v061-recovery-cert-cloud-rollout.py`, SHA256 `e78027c5b3ef579aa78e43a605e58e88dd3856594f88f0853f8f4cf154120cd5`. Preflight menolak jika Ready/traffic lama, kandidat gagal, image, IAM atau worker telah berubah; marker mencegah pengulangan build/update.

## Persetujuan tambahan yang diterima

Upload paket/helper koreksi tanpa credential ke Cloud Shell yang sama, lalu **satu Cloud Build tambahan**, timeout 600 detik, proyek `nusa-staging-hedaedike`. Update hanya image API ke digest hasil build dan periksa Ready/traffic 100%, konfigurasi runtime/IAM/worker tetap. Jika berhasil, lanjutkan rilis frontend dan pengujian recovery yang sudah disetujui sebelumnya.

Tidak menerapkan ulang fungsi Auth, migrasi, seed atau game E2E. Tidak mengubah password, IAM, secret, worker, scheduler, SMTP, verifikasi TLS atau kontrol biaya. Build dan penyimpanan image menambah pemakaian dalam target Rp50.000 tanpa cap; total tagihan belum diaudit. Persetujuan eksplisit satu build tambahan serta kelanjutan rilis diterima sebelum pelaksanaan.

Rencana mesin: `artifacts/v061-recovery-cert-release-plan.json`. Fungsi boolean Auth sudah diterapkan dan pemeriksaan grant lulus pada tahap sebelumnya. Tidak ada baris Auth atau game yang diubah oleh penerapannya.

## Pelaksanaan dan penyesuaian builder

Pemilik menyetujui build tambahan dan kelanjutan rilis. Cloud Build `8ace7029-3017-423b-b606-793a4a770013` kemudian FAILURE: Docker step memakai legacy builder dan menolak `COPY --chmod` karena memerlukan BuildKit. Build ini tidak menghasilkan image; rilis diteruskan melalui builder Cloud Shell seperti dijelaskan di bawah. Tidak ada job Cloud Build ketiga.

Cloud Shell yang sama memiliki Docker 29.9.2/buildx 0.38.1 dengan BuildKit. Paket source, Dockerfile, certificate dan tag image yang disetujui tetap sama; tidak mengganti kode atau menambah grant. Build langsung di Cloud Shell dipilih untuk melanjutkan pekerjaan tanpa membuat job Cloud Build ketiga. Helper `artifacts/v061-recovery-local-builder.py` membatasi build/pemeriksaan/push bersama-sama 600 detik, memeriksa file CA dalam filesystem image bermode 0444 dan identik byte-nya, mempertahankan USER nonroot, lalu memakai pemeriksaan image-only rollout semula. Deployment menunggu seluruh pemeriksaan tersebut berhasil. Registry tetap repository NUSA yang telah disetujui.

Cloud Shell tidak mengenakan biaya layanan tersendiri ([pricing resmi](https://cloud.google.com/shell/pricing)); penyimpanan image dan runtime tetap mengikuti pemakaian. Ini bukan klaim seluruh proses deployment bebas biaya. Batas satu job Cloud Build tambahan dipertahankan.

Unduhan layer image compiler lambat. Compiler `go version go1.27.3 linux/amd64` sudah tersedia langsung di Cloud Shell dan sama dengan ARG Dockerfile. Helper `artifacts/v061-recovery-host-compile.py` menghentikan hanya process group build milik tugas ini setelah memverifikasi PID/command, memakai sisa 335 dari anggaran waktu semula 600 detik, lalu membangun ketiga binary dari source yang diverifikasi dengan `CGO_ENABLED=0 go build -trimpath`. Tahap runtime diturunkan persis dari Dockerfile yang disetujui, hanya mengganti sumber COPY dari build stage menjadi output compiler yang sama. Base runtime, CA, nonroot dan entrypoint dipertahankan. Tidak ada kode aplikasi/dependency atau job Cloud Build tambahan. Mode CA dan byte file tetap harus diverifikasi pada image sebelum push/deploy.

Build dan pemeriksaan filesystem image berhasil: CA benar-benar 0444, byte identik dan USER tetap nonroot. Push Docker gagal koneksi; percobaan klien registry Go juga gagal mengambil dependency. Transfer image yang sudah jadi akhirnya memakai protokol OCI Registry V2 lewat HTTPS dengan identitas Google yang telah diotorisasi. Token hanya berada di memori proses dan dikirim ke origin registry NUSA yang tetap; tidak dicetak/disimpan atau diekspor ke Vercel. Dua puluh blob beserta manifest dipublikasikan dan digest dibaca ulang untuk verifikasi. Tahap transfer HTTPS memiliki timeout terpisah 180 detik; tidak ada build atau job Cloud Build tambahan.

API kemudian Ready dan 100% traffic pada `00006-jf2`. Rollout memverifikasi seluruh field runtime/annotation relevan, URL, IAM serta spec worker tetap. Frontend 61 file memakai paket yang sama, build produksi dan TypeScript lulus di Vercel. Bukti: `artifacts/v061-recovery-cert-cloud-execution.json`, `artifacts/v061-recovery-vercel-deploy.log`, `artifacts/v061-recovery-vercel-inspect.log`, dan `artifacts/v061-recovery-live-ui.json`. Screenshot UI: `artifacts/v061-recovery-unknown-email-live.png`.

Sebelum memakai pipeline Cloud Build legacy lagi, kompatibilitas Dockerfile/BuildKit perlu diperbaiki. Rilis ini berhasil melalui jalur yang dicatat di atas; status job Cloud Build yang gagal tetap FAILURE. Kartu sukses lulus fixture lokal dan telah dikonfirmasi pemilik setelah reset nyata, login dengan password baru dan karakter/progres yang sama. Bukti akhir ini berupa laporan pemilik, tanpa pembacaan password atau tautan pemulihan oleh agen. Konfirmasi signup masih menunggu uji tersendiri.
