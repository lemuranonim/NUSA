# NUSA v0.6 — penguatan dan pengujian lokal

1–2 November 2026. Tahap ini melanjutkan dunia yang sudah dimainkan, tanpa migrasi baru, reset, pemindahan database atau pembuatan akun hosted oleh agen.

## Hasil

- Pemilik melaporkan login Supabase berhasil. Browser kemudian memperlihatkan akun yang terhubung ke Arga Pratama dengan 85 NUS, 94 XP, energi 100 dan kunjungan Puspasari. Halaman akun tetap memuat karakter ini setelah API dimulai ulang; verifikasi Bearer oleh backend nyata tetap diwajibkan. Tidak ada token, password atau email pengguna yang diambil dari browser untuk pengujian.
- UI ID/EN untuk permintaan pemulihan kata sandi, formulir kata sandi baru dan kirim ulang konfirmasi tersedia. Email tetap kembali ke URL `/id/account` atau `/en/account` yang sudah diizinkan. Listener SDK menangkap `PASSWORD_RECOVERY` sejak client dibuat, lalu halaman akun mengarahkan ke formulir pemulihan. Penanda UI ini bukan otorisasi: identitas diperiksa kembali melalui `getUser` sebelum `updateUser`.
- Setelah kata sandi berhasil diubah, aplikasi meminta pencabutan refresh session secara global dan keluar. Jika sign-out gagal, UI membedakan password yang sudah berubah dari sign-out yang belum terkonfirmasi, serta menyediakan retry tanpa mengganti password lagi. JWT yang sudah diterbitkan tetap dapat berlaku hingga kedaluwarsa; pencabutan refresh token bukan invalidasi instan semua access token.
- Respons email tidak mengungkap ada/tidaknya suatu akun. Provider error tidak diteruskan mentah. Tombol kirim ulang memiliki jeda UI satu menit; pembatasan otoritatif tetap milik Supabase. Kata sandi baru harus cocok dan berukuran 8–128 karakter.
- Halaman akun hanya menawarkan pembuatan karakter setelah backend mengonfirmasi `CHARACTER_NOT_CREATED`. Gangguan jaringan atau penolakan autentikasi menampilkan retry, tidak dianggap sebagai karakter yang hilang. Sign-out gagal juga tidak dilaporkan berhasil.
- Panel `/id/operations` dan `/en/operations` menampilkan jumlah/usia antrean, lease kedaluwarsa, kegagalan terminal dan peringatan lag lebih dari 90 detik. API memeriksa grant `operations.read` pada setiap permintaan. Akun pemain nyata ditolak; tidak ada grant operator yang ditambahkan ke dunia aktif.
- Pemeriksaan Dashboard Supabase menemukan banyak penolakan Realtime ketika hanya Auth yang sudah dikonfigurasi. Client sebelumnya membuka channel meskipun publisher/policy belum aktif. `/v1/auth/config` kini mengirim `realtime_enabled`; browser tidak mengotorisasi atau membuka channel ketika flag tidak ada/false. Polling API tetap berjalan. Saat flag aktif, subscription tetap privat, memfilter world dan payload tidak valid, mengabaikan event ID yang sudah diterima, serta dibersihkan ketika efek dibatalkan.

## Verifikasi

| Pemeriksaan | Hasil |
| --- | --- |
| PostgreSQL integration | 60 top-level test lulus, termasuk 5 tambahan pada runtime |
| Logika frontend Auth/Realtime | 12 test Node lulus: 8 pemulihan akun + 4 lifecycle/gate Realtime; tidak mengirim email atau mengganti password nyata |
| Go unit dan vet | Lulus |
| TypeScript | Lulus |
| Build Next.js serta executable API/worker | Lulus; API lokal dijalankan kembali |
| Cross-build Linux amd64 | API dan worker lulus; container belum dijalankan |
| Audit dependensi produksi npm | 0 advisori dilaporkan registry saat pemeriksaan; bukan audit keamanan kode secara menyeluruh |
| Browser | Akun nyata terhubung, formulir ID/EN, kirim ulang konfirmasi, penolakan operator dan progres tetap terbaca |
| Perubahan schema | Tidak ada; migration 001–009 tetap |

`npm run test:auth` memakai dukungan TypeScript Node 24. Node dapat mengeluarkan peringatan deteksi ES module untuk helper `.ts`; tes tetap lulus dan tidak membutuhkan paket tambahan.

### Alur pemain lintas domain

`TestPostgresArchitecturePlayerChangesWorldJourney` membuat tiga karakter melalui HTTP/JWT fixture dan memakai command layanan untuk bekerja, menerima upah, membeli GRAIN, memproduksi FOOD, menjual hasilnya, membentuk koperasi dan memberi kontribusi. Mandat anggota meneruskan proposal. Pemerintah NPC menjalankan persetujuan, pengadaan, pembayaran dan konstruksi melalui handler yang sama dengan worker. Fasilitas selesai menaikkan indikator dunia tepat sekali dan histori terlihat pada read model.

Tidak ada SQL yang dipakai untuk memberi uang, stok, jabatan, keanggotaan atau status proyek pada alur ini. Waktu dimajukan melalui parameter handler di database uji. Audit jurnal, saldo dan inventory tetap nol selisih; supply 10.000.000 NUS tetap. Ini bukti integrasi lokal API/service, bukan pengganti perjalanan browser penuh pada deployment hosted.

### Pengaitan dan batas akses

Tes tambahan membuktikan pengaitan karakter mempertahankan hash uang/inventory/progres, mencabut sesi lokal, tetap idempotent setelah respons hilang, menolak pencurian memakai cookie lama dan menolak karakter kedua pada akun yang sama. Invalid Bearer tidak jatuh ke cookie lokal; Origin asing ditolak. Mode produksi menolak endpoint onboarding dan pengaitan lokal.

Tes operasi menyiapkan dan mencabut grant hanya di database uji. Lease kedaluwarsa, pekerjaan terminal dan lag terdeteksi; pencabutan grant langsung menutup pembacaan berikutnya dan respons metrik tidak berisi nama/token pemain.

### Beban baca lokal

100 identitas berbeda melakukan 200 permintaan pada `/v1/characters/me` dan `/v1/dashboard` secara serentak melalui server loopback. Semua respons berhasil, tanpa pertukaran identitas. Dua run lokal mencatat P95 517 ms dan 409 ms; durasi burst masing-masing 626 ms dan 484 ms. Hasil ini tidak menunjukkan target di bawah 500 ms sudah konsisten terpenuhi.

Ini pengukuran burst singkat pada PostgreSQL/komputer lokal yang juga menjalankan aplikasi. Belum mencakup beban berkelanjutan, mutasi campuran, koneksi Realtime, latensi internet, proxy/rate-limit produksi, atau compute staging. Hasil tidak dipakai sebagai sertifikasi kapasitas 100 pemain hosted.

## Bukti dan cara menjalankan

- [Regresi lengkap](../artifacts/v06-hardening-regression.log)
- [Alur lintas domain](../artifacts/v06-hardening-journey.log)
- [Pemeriksaan Auth/Realtime setelah perbaikan](../artifacts/v06-hardening-runtime-final.log)
- [Operasi dan beban awal](../artifacts/v06-hardening-operations-load.log)
- [Build](../artifacts/v06-hardening-build.log)
- [Audit dependensi](../artifacts/v06-dependency-audit.json)
- [Pemeriksaan akhir](../artifacts/v06-hardening-final.json)
- [Akun nyata terhubung](../artifacts/v06-real-linked-account.png)
- [Pemulihan akun](../artifacts/v06-account-recovery.png)
- [Penolakan akses operator](../artifacts/v06-operations-denied.png)

Jalankan `npm run test:auth`, `npm run typecheck`, `npm run test:api`, `node scripts/go.mjs vet ./...`, dan `npm run test:world:integration`. Tes PostgreSQL membuat/menghapus hanya database `nusa_test_*` terpisah; jangan mengganti koneksi tes dengan database hosted yang menyimpan pemain.

## Batas verifikasi

Pengiriman email pemulihan/konfirmasi ulang dan penggantian password nyata belum diuji. Agen tidak mengirim email atau mengisi/mengganti kredensial pemain. Konfirmasi email pada proyek tetap aktif. Private Broadcast, container runtime, IAM/secret provisioning, monitoring eksternal dan uji staging/soak masih merupakan tahap tersendiri. Pemilik kemudian membuka konsol cloud dan memilih proyek Google Cloud baru khusus NUSA; pembuatan/penyiapan staging tidak berarti aplikasi telah dideploy.
