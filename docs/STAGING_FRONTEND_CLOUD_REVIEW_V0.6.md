# Review frontend staging NUSA

Backend privat sudah lolos uji. Pemilik memberi persetujuan khusus **“Setujui frontend dan WIF”**; tahap deployment dan smoke read-only kini **selesai**. Target Google Cloud `nusa-staging-hedaedike / 299028666737` dan team Vercel `luksuri-reka`. Proyek baru `nusa-staging` sekarang Ready di **https://nusa-staging.vercel.app/id**. Pemilik sudah mengonfirmasi login dan pembuatan karakter online; perjalanan E2E-001 penuh masih perlu diverifikasi.

## Hasil yang akan dipasang

- Proyek Vercel baru **nusa-staging**, memakai paket frontend yang sudah dibangun: `artifacts/staging-source-713b0657b00cce8f/web`, 56 file/659.485 byte, source manifest SHA256 `713b0657b00cce8fda27a1089fc04f004b1e48404b99044b3dfcef463fe0d41e`. Seluruh hash file diperiksa kembali setelah uji build dan cocok. Root aplikasi `apps/web`; install dari lockfile di root workspace; Next.js 16.4.3. Paket tidak menyertakan backend Go, database, environment privat, log atau credentials.
- Deploy frontend pada target **production milik proyek staging ini**, menggunakan domain HTTPS `vercel.app` yang benar-benar ditetapkan Vercel. Halaman/login dapat diakses melalui URL internet; data pribadi dan mutasi tetap memerlukan JWT pemain. URL yang ditetapkan harus dicatat sebelum mengubah origin/redirect. Tidak menggunakan wildcard domain.
- Login CLI resmi Vercel diperlukan untuk upload dari lokal tanpa membuat/push repo GitHub. Flow login menyimpan akses CLI pada direktori privat yang diabaikan `D:\NUSA\.vercel\cli`; jangan mencetak token, memakai token di argumen, atau menyalinnya ke source. Izin login akun CLI dapat mencakup resource akun/team lain; **operasi agen dibatasi hanya proyek NUSA baru**, bukan klaim bahwa kredensial CLI otomatis terbatas per proyek. Layar otorisasi dan scope aktual harus ditinjau; jika berbeda material, hentikan sebelum menyetujuinya. Tidak membeli plan, add-on atau domain.

## Penghubung akses baru

Script yang dapat ditinjau: `deployments/cloud-run/prepare-vercel-federation.py`. Tanpa `--apply`, hanya mencetak rencana. ID proyek/team Vercel yang tepat wajib diambil dari metadata proyek baru; placeholder/wildcard tidak diterima dan resource lama yang tak dikenal tidak ditimpa.

| Resource | Batas akses |
| --- | --- |
| SA baru `nusa-vercel-invoker@nusa-staging-hedaedike.iam.gserviceaccount.com` | `roles/run.invoker` hanya pada layanan `nusa-api-staging` di europe-west1 |
| WIF pool `nusa-vercel`, provider `nusa` | Issuer `https://oidc.vercel.com/luksuri-reka`, audience `https://vercel.com/luksuri-reka`; exact owner_id, project_id dan nama `nusa-staging`; hanya environment `production` dan subject persis proyek itu |
| Principal WIF proyek tersebut | `roles/iam.workloadIdentityUser` hanya pada SA invoker baru, agar server dapat meminta ID token jangka pendek |

Frontend tidak memperoleh Secret Accessor, URI database, JSON key Google, password runtime, service-role Supabase atau hak menjalankan worker/migrasi. Backend tetap mewajibkan IAM dan JWT pemain; tidak ada `allUsers` atau `allAuthenticatedUsers`. Kompromi deployment/server frontend NUSA dapat mengakses API sesuai identitas invoker dan batas autentikasi aplikasi; karena itu grant WIF ini merupakan akses baru yang perlu persetujuan khusus.

Environment server Vercel hanya berisi konfigurasi non-rahasia berikut:

```
NUSA_BACKEND_AUTH_MODE=google-oidc
NUSA_WORLD_API_URL=https://nusa-api-staging-7cslwwrqeq-ew.a.run.app
NUSA_GCP_WIF_AUDIENCE=//iam.googleapis.com/projects/299028666737/locations/global/workloadIdentityPools/nusa-vercel/providers/nusa
NUSA_GCP_INVOKER_SERVICE_ACCOUNT=nusa-vercel-invoker@nusa-staging-hedaedike.iam.gserviceaccount.com
```

Setelah domain produksi proyek staging terverifikasi, ubah `ALLOWED_ORIGINS` API dari `https://nusa-staging.invalid` ke exact origin tersebut. Tambahkan callback Supabase Auth untuk `https://DOMAIN/id/account` dan `/en/account`; pertahankan callback localhost yang sudah dipakai. Site URL dapat diarahkan ke domain staging yang sama. Callback palsu/wildcard tidak ditambahkan. Ini perubahan konfigurasi login, bukan perubahan password atau pembuatan akun pemain oleh agen.

## Verifikasi dan batas tahap

Uji frontend HTTPS, ID/EN, `/v1/auth/config` melalui BFF nyata, pertukaran OIDC/WIF, penolakan JWT palsu dan penolakan akses langsung anonim ke Cloud Run. Login akun nyata dilakukan pemilik bila diperlukan; tidak meminta password pemain di chat. Jangan mengklaim perjalanan pemain hosted lengkap sebelum berhasil diuji.

Tahap ini tidak membuat scheduler periodik, mengaktifkan Broadcast, mengirim email recovery, mengubah saldo/progres lokal, atau menjalankan ulang worker. Pekerjaan berwaktu pada staging belum diproses berkala. Biaya tetap mengikuti pemakaian pada tujuan uji Rp50.000; tidak ada enforcement budget, cap atau alert sesuai keputusan pemilik. Tidak ada peningkatan paket Vercel.

Dasar teknis: [Vercel OIDC claims](https://vercel.com/docs/oidc/reference), [Vercel–GCP](https://vercel.com/docs/oidc/gcp), [Google Cloud Run dan WIF](https://docs.cloud.google.com/iam/docs/tutorial-cloud-run-workload-id-federation), [Vercel CLI login](https://vercel.com/docs/cli/login).

## Hasil pelaksanaan

- Pemilik menyelesaikan 2FA Vercel; CLI `whoami` berhasil. Direktori `.vercel/cli` diabaikan Git/upload dan ACL dibatasi kepada pengguna Windows aktif serta SYSTEM. Source checker juga menolak `.vercel` jika file di dalamnya kelak terlacak; pemeriksaan 229 file lulus.
- ID proyek nyata `prj_5seHpjIuByXniutouD4OXVYxffH7`, owner `team_y9oN5QKgeCSWG9Qbmnl3Ixmk`. Script federation SHA256 `C4A41D0A96F6289B38A9997C677345E39ECC2856083A0FCBFD8370DE629B2186` cocok di remote dan berhasil diterapkan. Describe provider dan policy SA/layanan mengonfirmasi exact production-only trust serta grant yang tercantum di atas. Tidak ada binding publik/Secret Accessor untuk Vercel.
- Vercel mengonfirmasi **56 deployment files**. Root `apps/web`, Next.js 16.4.3, Node.js 24.x dan `npm ci --prefix ../..`; production build/TypeScript lulus. Pengisian environment awal melalui PowerShell menambahkan newline, kemudian empat nilai itu dikoreksi memakai stdin tanpa newline sebelum build.
- Deployment awal `dpl_21Ny4bvHPD2YNVui9qCBvqzAw8ao` sukses. QA menemukan empat pasang label ID/EN pada ekonomi masih menyebut profil lokal; label diganti agar konsisten dengan akun/karakter dan dirilis sebagai `dpl_2rJvRiJFLK1C5V9TAoHFKEQSMMm6` (Ready). Paket final tetap 56 file/659.500 byte, manifest `e846356d2d54022b53cbdc34e99f89d39986e1e55a60e7f6a139f0a938db45ff`; hanya frontend paket baru yang diunggah, image backend tidak dibangun ulang.
- API revision `nusa-api-staging-00002-mnp` Ready dengan `ALLOWED_ORIGINS=https://nusa-staging.vercel.app`; IAM tetap privat. Site URL Supabase memakai origin yang sama. Enam callback exact ID/EN tersedia untuk hosted, `127.0.0.1:3000` dan `localhost:3000`, tanpa wildcard.
- Smoke final `2026-11-02T01:28:37.888Z` lulus: ID/EN/akun 200, BFF Auth/inspector 200, karakter tanpa sesi dan JWT palsu 401, Cloud Run anonim 403, cache private/no-store dan tidak ada header token workload yang terekspos. Audit ledger/saldo/inventory tetap nol selisih. Ini bukan uji load P95 <500 ms; beberapa request tunggal melebihi 500 ms, dan region functions masih default iad1.
- Agen tidak membuat karakter baru, mengambil token pemain dari browser, menjalankan worker tambahan, mengaktifkan scheduler/Broadcast, menaikkan paket atau menyimpan kontrol biaya. Pemilik kemudian mengonfirmasi login dan membuat karakter baru di staging melalui HP. Alur penuh hosted belum diuji; progres localhost tetap pada dunia lokal terpisah.

Catatan terstruktur: `artifacts/v06-frontend-cloud-execution.json`; smoke `artifacts/v06-hosted-frontend-smoke.json`; log build `artifacts/v06-vercel-deploy.log` dan `artifacts/v06-vercel-deploy-copy-fix.log`; policy `artifacts/v06-wif-iam-observed.txt`; bukti UI `artifacts/v06-hosted-economy.png` dan `artifacts/v06-supabase-hosted-callbacks.png`.
