# Email akun NUSA

Template konfirmasi dan reset kata sandi mengikuti warna/wordmark NUSA dengan layout tabel, CSS inline, CTA dan tautan cadangan. File `id/` adalah pilihan awal Indonesia; `en/` menyediakan alternatif English. Pilih satu bahasa pada konfigurasi template proyek. Pemilihan bahasa otomatis per pengguna belum dihubungkan.

| Supabase Authentication → Email Templates | Subject | Body |
| --- | --- | --- |
| Confirm sign up | `id/confirmation.subject.txt` | `id/confirmation.html` |
| Reset password | `id/recovery.subject.txt` | `id/recovery.html` |

Salin isi file, bukan nama filenya. Pertahankan `{{ .ConfirmationURL }}` pada tombol dan tautan cadangan; Supabase mengisi token, jenis verifikasi dan redirect yang diizinkan. Jangan menggantinya dengan URL `/account` biasa. Template tidak mengubah password, callback, expiry, kebijakan konfirmasi, atau data pemain.

Regenerasi file: `node scripts/write-auth-email-templates.mjs`. HTML dapat dibuka untuk review visual; tautan placeholder pada file lokal tidak dapat dipakai untuk login. Tidak ada logo eksternal, tracker atau font jarak jauh.

## Pengiriman dan pengujian

Pemilik mengonfirmasi penggunaan layanan email bawaan Supabase pada 3 November 2026. Mengganti subject/body dapat memberi branding NUSA. Nama/alamat pengirim serta domain email adalah konfigurasi terpisah, dan pengiriman ke pemain umum memerlukan SMTP yang sesuai. Menurut dokumentasi resmi saat diperiksa, SMTP bawaan membatasi alamat tujuan pada anggota tim proyek dan dua email per jam; status itu dapat berubah.

Setelah menyimpan template pada proyek `hedaedikezigythywwsj`, verifikasi dengan alamat uji yang dikendalikan pemilik: konfirmasi signup, kemudian recovery melalui `/id/account/forgot-password`. Pemilik membuka email dan mengisi password baru sendiri. Pastikan kembali ke origin NUSA HTTPS, login berhasil, dan karakter yang sama terbaca. Pengujian fixture UI/provider bukan bukti email benar-benar terkirim.

**Status 4 November:** custom SMTP Zoho yang diisi pemilik sudah tersimpan dan aktif (`smtp.zoho.com:587`, sender name NUSA). Template Indonesia **Confirm sign up** dan **Reset password** sudah dipasang dan subject/HTML-nya cocok dengan file lokal setelah dibuka ulang dari Supabase. Perbandingan mengabaikan CSS bawaan preview saja; `{{ .ConfirmationURL }}` tetap utuh. Varian English tetap alternatif lokal. Bukti: [konfirmasi live](../../../artifacts/v061-supabase-confirmation-template-live.png), [recovery live](../../../artifacts/v061-supabase-recovery-template-live.png), [catatan verifikasi](../../../artifacts/v061-email-execution.json).

Pemilik melaporkan email recovery masuk, password baru bisa login dan karakter/progres tetap sama pada 4 November. Perbaikan pesan sukses dan pengecekan email tidak terdaftar sudah dirilis. Delapan probe hosted serta UI live alamat sintetis lulus; pemilik juga sudah mengonfirmasi kartu sukses versi baru, login dan progres tetap sama setelah reset nyata. Konfirmasi signup masih menunggu uji tersendiri. Tidak ada pengiriman email atau penggantian password oleh agen, dan tidak ada upgrade paket. [Setup SMTP Zoho](../../../docs/SMTP_ZOHO_SETUP.md) mencatat field nonrahasia dan batas verifikasi. Sebelumnya UI Free meminta custom SMTP untuk mengedit template; screenshot `artifacts/v061-supabase-email-plan-restriction.png` merekam tahap tersebut.

Referensi: [Supabase Email Templates](https://supabase.com/docs/guides/auth/auth-email-templates), [Custom SMTP](https://supabase.com/docs/guides/auth/auth-smtp).
