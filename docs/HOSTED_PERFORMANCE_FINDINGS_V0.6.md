# Baseline performa hosted v0.6

2 November 2026, 21:50 Asia/Bangkok. Pengukuran menggunakan tiga identitas E2E terverifikasi, jalur HTTPS Vercel → WIF → API privat → Supabase, 80 GET berurutan (20 sampel per route). Tidak menjalankan command game atau mengubah konfigurasi layanan. Artefak lengkap: `artifacts/v06-hosted-e2e-read-baseline-2026-11-02T14-50-35-656Z.json`.

| Route | Median | P95 | Maksimum |
| --- | --- | --- | --- |
| Character | 538 ms | 594 ms | 700 ms |
| Dashboard | 1.317 ms | 1.377 ms | 1.563 ms |
| Economy | 1.395 ms | 1.737 ms | 1.852 ms |
| Region | 679 ms | 813 ms | 828 ms |

Semua 80 pembacaan berhasil, tetapi target GDD P95 <500 ms belum tercapai. Pengukuran ini mencakup jaringan operator, cold/warm variability, autentikasi workload dan pembacaan database. Ini baseline satu jaringan dengan tiga akun, bukan load/soak representatif 50–100 pemain atau profil server-only. Jangan menyimpulkan akar penyebab hanya dari angka total.

## Langkah diagnosis berikutnya

1. Bandingkan latency request Cloud Run dengan timing ujung-ke-ujung pada request IDs yang sama. Pisahkan RTT operator/CDN, BFF, token exchange dan SQL; jangan log JWT/DSN atau konten pribadi.
2. Periksa penempatan function Vercel yang saat deploy awal menggunakan default iad1, sementara API berada di europe-west1 dan database eu-west-1. Dokumentasi Vercel menyarankan function dekat data source, menyediakan konfigurasi `regions`, dan membatasi Hobby pada satu region. Kandidat uji satu region Eropa dapat disiapkan setelah E2E, lalu diukur ulang dengan skenario sama; tidak mengklaim hasil lebih cepat sebelum diuji.
3. Profile `Life.View`/`Economy.View`, yang menyusun banyak query berurutan dalam transaksi read-only. Route dashboard hanya memakai subset data Life.View tetapi saat ini mengambil model lengkap. Kurangi query/roundtrip yang memang tidak digunakan, sambil mempertahankan snapshot/ownership dan cache private/no-store. Ini inferensi dari kode dan selisih timing, bukan bukti profil SQL.
4. Nilai biaya pertukaran WIF per request. Jika perlu reuse token invocation, batasi di memori server dengan key origin/audience/SA yang tepat, TTL pendek, single-flight dan uji kegagalan/revokasi; JWT pemain tetap terpisah. Jangan cache data/wallet pribadi antar pemain atau melonggarkan IAM untuk mengejar angka.
5. Setelah perbaikan terverifikasi, lakukan read benchmark yang sama dan beban alpha representatif. Lulus baseline kecil saja belum menutup gate GDD.

Referensi primer: [konfigurasi region Vercel](https://vercel.com/docs/functions/configuring-functions/region), [OIDC Vercel](https://vercel.com/docs/oidc). Tidak ada region, IAM, deployment, paket atau kontrol biaya yang diubah dalam pengukuran ini.

## Probe kandidat sebelum deployment

Kandidat lokal membatasi dashboard pada profile/reputation yang benar-benar dipakai respons, mengelompokkan query ekonomi dengan pgx Batch dalam transaksi read-only repeatable-read yang sama, serta memproyeksikan energi yang pulih saat istirahat tanpa write dalam metode read model. Rumus read/persist memakai helper SQL yang sama dan tetap mengecualikan waktu bekerja. `/v1/characters/me` dapat membaca energi terhitung tanpa bergantung pada request Life/Economy lain yang memperbarui Activity. Tidak ada migrasi, perubahan resep/ruleset, grant atau pemindahan data.

Pemeriksaan jalur HTTP berikutnya menemukan `economy.HTTP.session` tetap memanggil Activity saat autentikasi beberapa GET, termasuk Life/Economy/dashboard. Hook tersebut dapat memperbarui profil/presence turunan sebelum View; kandidat tidak mengubahnya. UI test account sudah memperlihatkan energi 100 pada deployment lama. Maka tidak ada bukti UI aktif macet permanen pada energi nol, dan klaim read-only hanya untuk View/proyeksi/probe SELECT, bukan seluruh request HTTP. Hook ini juga perlu diperhitungkan saat memisahkan latency SQL murni dari latency HTTP; menghapusnya bukan bagian paket kandidat.

69 test PostgreSQL tingkat atas lulus (`artifacts/v06-read-model-regression.log`), termasuk ownership anonim/pemain, batch error/rollback, runtime-role boundaries, kesamaan full/compact response, pemulihan pecahan menit, work overlap dan HTTP contract. Vet dan cross-build Linux API/worker juga lulus. Burst lokal 100 pemain/200 reads P95 345 ms; angka lokal bukan sertifikasi staging.

Probe `scripts/profile-staging-reads.mjs` membandingkan source baseline immutable `9860a5b7951f2be5` dengan kandidat secara berurutan melalui satu koneksi TLS verify-full ke Supabase. Role runtime scoped, default transaksi read-only, tiga fixture E2E diverifikasi, sepuluh sampel per model. Probe tidak membuka runtime/server, menjalankan seed/migrasi/worker atau menulis game. Tidak memasang optional full-view hooks; baseline dan kandidat memakai kondisi yang sama.

| Model baca langsung SQL | Baseline median / maksimum | Kandidat median / maksimum |
| --- | --- | --- |
| Dashboard | 3.415 / 6.484 ms | 1.003 / 1.636 ms |
| Economy | 4.399 / 8.562 ms | 811 / 1.425 ms |

Artefak: `artifacts/v06-staging-read-profile-baseline-2026-11-02T15-32-34-8177615Z.json` dan `artifacts/v06-staging-read-profile-candidate-2026-11-02T15-40-24-0553462Z.json`. Median menurun sekitar 71% / 82% pada jalur ini. Jaringan operator ke SQL memiliki RTT berbeda dari jalur HTTP Cloud Run; jangan membandingkan angka ini langsung dengan tabel hosted di atas atau menganggap target P95 HTTP sudah lulus. Konfigurasi layanan tetap tidak berubah selama E2E. Pada saat probe ini kandidat belum deployed; rollout berikutnya dicatat di bawah.

## Pengukuran setelah update API

Pemilik menyetujui satu build baru dan update API. Build `c2ecce01-2f1d-4bf1-9ab4-090e74ecb3af` SUCCESS sekitar92detik. API revision `nusa-api-staging-00003-rqm` Ready/traffic100%, digest `sha256:9a77dd6d20c2725fcb0cee93263c90d0b3fdaca91621d15b4d16278aab33a717`. Hanya image API berubah; env/secret reference, command, resources, IAM, URL, scale dan image worker dibandingkan serta tetap sama. Frontend tetap pada region/config semula. [Review dan hasil rollout](STAGING_READ_MODEL_REVIEW_V0.6.md).

Run mulai23:39:12 WIB menggunakan skenario sama:80 GET berurutan, tiga login uji,20 sampel per route, tanpa command aset. Semua80 berhasil. Angka tabel **median / P95 dalam ms**:

| Route | Sebelum update | Sesudah update |
| --- | --- | --- |
| Character | 538 / 594 | 537 / 600 |
| Dashboard | 1.317 / 1.377 | 1.008 / 1.097 |
| Economy | 1.395 / 1.737 | 991 / 1.175 |
| Region | 679 / 813 | 667 / 865 |

P95 dashboard turun sekitar20%, ekonomi sekitar32%; Character/Region tidak membaik pada sampel ini. Hasil selaras dengan pengurangan query pada dua route yang diubah, tetapi variasi jaringan/cache/background traffic tidak dikendalikan penuh. **Target P95<500ms tetap belum tercapai.** Ini bukan beban/soak representatif, bukan server-only timing dan bukan bukti kapasitas100pemain hosted. Artefak `artifacts/v06-hosted-e2e-read-baseline-2026-11-02T16-39-12-467Z.json` dibanding baseline14:50:35Z. Nama file baseline dipertahankan oleh runner; revision aktif pembanding dicatat dalam `artifacts/v06-read-model-cloud-execution.json`.

Batas Auth/ownership/energi serta audit sesudah rollout lulus: `artifacts/v06-hosted-e2e-boundaries-2026-11-02T16-37-16-088Z.json`, `artifacts/v06-hosted-worker-smoke-2026-11-02T16-38-42-608Z.json`, dan audit proyek/worker16:42:07Z. Tidak ada alasan mengulang80 GET pada revision/config yang sama tanpa perubahan atau concern baru. Diagnosis berikutnya tetap pemisahan timing BFF/WIF/API/Activity/SQL dan evaluasi penempatan function Vercel; perubahan frontend/region belum disetujui/dijalankan pada tahap API ini.
