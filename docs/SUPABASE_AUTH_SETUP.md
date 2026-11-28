# Supabase Auth untuk NUSA lokal

Proyek Auth yang diberikan pemilik sudah terhubung lewat root `.env.local` yang diabaikan Git. `npm run dev` dan `npm run preview` memuat file tersebut untuk backend dan frontend; variabel proses yang sudah ada tetap diprioritaskan. Jangan mengganti publishable key dengan secret/service-role key. Executable API/worker terpisah tetap memakai environment dari hosting.

Dokumen ini menjelaskan mode lokal. Staging online memiliki database game Supabase terpisah dari PostgreSQL lokal dan dibahas di [status GDD](GDD_V0.6_STATUS.md). Pada 4 November, SMTP Zoho dan dua template NUSA Indonesia aktif; pemilik melaporkan email recovery, password baru/login serta karakter yang sama berhasil. Perbaikan pesan sukses dan pengecekan email staging sudah diuji lokal, belum dirilis; signup confirmation masih terbuka. Rincian [email staging](SMTP_ZOHO_SETUP.md).

Supabase menangani identitas akun. Dunia, karakter, dompet, inventory dan progres masih berada di PostgreSQL lokal NUSA. Konfigurasi ini tidak memindahkan database permainan, menerapkan migrasi ke Supabase, mengaktifkan private Broadcast atau menerbitkan aplikasi.

## Konfigurasi Dashboard

Buka [Authentication → URL Configuration](https://supabase.com/dashboard/project/hedaedikezigythywwsj/auth/url-configuration) pada proyek yang diberikan. Untuk pemakaian lokal di komputer ini:

- Site URL: `http://127.0.0.1:3000`
- Redirect URLs: `http://127.0.0.1:3000/id/account`, `http://127.0.0.1:3000/en/account`, `http://localhost:3000/id/account`, `http://localhost:3000/en/account`.

Form pendaftaran mengirim `emailRedirectTo` menuju halaman akun dengan origin dan bahasa saat mendaftar. Supabase harus mengizinkan URL ini; jika tidak, provider dapat memakai Site URL sebagai pengganti. Gunakan origin/browser yang sama untuk pendaftaran dan konfirmasi agar sesi karakter lokal tersedia ketika dihubungkan. Saat deployment, tambahkan URL HTTPS domain sebenarnya dan ubah Site URL. Konfigurasi Dashboard belum dapat diperiksa atau diubah dengan publishable key.

Rujukan: [Redirect URLs](https://supabase.com/docs/guides/auth/redirect-urls).

## Email dan akun

Endpoint publik proyek menunjukkan email/password aktif, signup diizinkan dan konfirmasi email diwajibkan. Pemilik kemudian melaporkan login berhasil; browser memperlihatkan Arga Pratama terhubung ke akun dengan progres sebelumnya. Agen tidak membuat akun atau mengirim email dalam pemeriksaan ini. Pengiriman email konfirmasi belum diamati secara terpisah.

Jika belum memasang SMTP sendiri, layanan email bawaan Supabase hanya mengirim ke alamat anggota tim proyek dan membatasi pengiriman menjadi dua email per jam. SMTP khusus diperlukan untuk pendaftaran email pemain umum. Jenis paket Free tidak perlu diubah hanya untuk menghubungkan Auth; status SMTP aktual tidak dapat diperiksa dengan publishable key. Jangan menonaktifkan konfirmasi email sebagai jalan pintas untuk membuka pendaftaran publik.

Rujukan: [SMTP Supabase](https://supabase.com/docs/guides/auth/auth-smtp), [batas Auth](https://supabase.com/docs/guides/auth/rate-limits).

1. Buka [halaman akun NUSA](http://127.0.0.1:3000/id/account), lalu daftar memakai emailmu sendiri dan konfirmasi emailnya.
2. Masuk di origin/browser yang menyimpan karakter lokal.
3. Pilih **Gunakan karakter lokal di perangkat ini** untuk melanjutkan progres yang sudah dimainkan. Pilih **Buat karakter** hanya bila ingin memulai karakter baru pada akun yang belum punya karakter.

Pengaitan memerlukan JWT valid dan bukti sesi karakter lokal, hanya tersedia dalam mode lokal dan tidak menyalin saldo atau barang. Satu akun hanya dapat memiliki satu karakter pada dunia yang sama.

## Pemulihan dan konfirmasi ulang

Halaman akun memiliki tautan **Lupa kata sandi? / Pulihkan kata sandi** dan **Kirim ulang email konfirmasi**. Permintaan email kembali ke `/id/account` atau `/en/account`, memakai Redirect URLs yang sama dengan pendaftaran. Event `PASSWORD_RECOVERY` dari SDK mengarahkan ke formulir `/id/account/recovery` atau `/en/account/recovery`; route formulir ini tidak perlu menjadi redirect email terpisah.

Form kata sandi memeriksa kecocokan dan identitas melalui provider sebelum memperbarui password. Setelah berhasil, aplikasi meminta sign-out global; access token yang sudah diterbitkan dapat bertahan sampai expiry. Kegagalan sign-out dilaporkan terpisah agar retry tidak mengubah password dua kali. Komponen recovery dipertahankan saat actor berubah agar hasil sukses tidak hilang; gameplay tetap menghapus state privat pada pergantian actor. Jeda kirim ulang satu menit pada UI melengkapi rate limit provider.

Pada staging, permintaan recovery lebih dahulu menjalankan `POST /v1/auth/recovery-check`. Atas permintaan dan persetujuan pemilik, UI sengaja membedakan email yang tidak terdaftar. Fungsi boolean `core.auth_email_registered(text)` memberi EXECUTE hanya ke role API tanpa SELECT langsung pada tabel Auth. Endpoint dibatasi 30 cek global dan 3 per email per menit UTC; bucket hanya memuat hash. Gangguan lookup menghentikan permintaan, dan email tidak terdaftar tidak diteruskan ke SDK email. Mode lokal tetap memakai respons netral provider; pengiriman ulang konfirmasi signup mengikuti provider.

Rilis 4 November aktif pada API `00006-jf2` dan frontend `dpl_8wbKbZ4VUA3TfT8sY169uaxmz23w`. Delapan probe hosted dan UI live alamat sintetis lulus. Pemilik mengonfirmasi email masuk, kartu sukses versi baru muncul setelah reset, password baru dapat login dan karakter/progres tetap sama. Hasil reset nyata berupa laporan pemilik; agen tidak membaca credential atau tautan pemulihan. Konfirmasi signup baru belum ditutup. [Hasil dan batas verifikasi](STAGING_AUTH_RECOVERY_CERT_REVIEW_V0.6.1.md), [Supabase password recovery](https://supabase.com/docs/reference/javascript/auth-resetpasswordforemail), [hasil lokal](LOCAL_HARDENING_V0.6.md).

## Pemeriksaan koneksi

Pada 1 November 2026, endpoint settings dan JWKS proyek merespons; JWKS menyediakan satu kunci ES256. Ini membuktikan konektivitas/provider tersedia, bukan hasil uji pendaftaran, pengiriman email, sesi akun nyata atau pengaitan karakter. Pemeriksaan lanjutan dicatat di [verifikasi v0.6](VERIFICATION_V0.6.md).
