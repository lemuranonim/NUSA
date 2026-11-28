# SMTP Zoho untuk akun NUSA

4 November 2026. Custom SMTP pada proyek Supabase NUSA `hedaedikezigythywwsj` sudah aktif dan tersimpan. Pemeriksaan melalui halaman SMTP baru menunjukkan toggle aktif, Save changes nonaktif, host `smtp.zoho.com`, port `587`, dan nama pengirim `NUSA`. Pengirim/username yang disiapkan adalah `hello@luksurireka.com`. Pemilik mengonfirmasi paket Zoho gratis; pusat data akun yang sebelumnya terbaca United States. Host mengikuti dokumentasi Free Organization US. Password/App Password diisi langsung oleh pemilik; agen tidak membaca atau menyimpan credential tersebut.

Template **Confirm sign up** dan **Reset password** versi Indonesia sudah dipasang. Keduanya dibuka ulang dari Supabase dan subject serta seluruh HTML preview cocok dengan file lokal; perbandingan hanya mengabaikan satu blok CSS yang ditambahkan UI preview Supabase. Tiga kemunculan `{{ .ConfirmationURL }}` pada masing-masing template dipertahankan. Bukti: `artifacts/v061-supabase-confirmation-template-live.png`, `artifacts/v061-supabase-recovery-template-live.png`, dan `artifacts/v061-email-execution.json`. Varian English masih tersedia sebagai file alternatif lokal, belum dipasang otomatis per pengguna.

**Pemilik melaporkan email recovery masuk, password baru bisa login dan karakter/progres tetap sama pada 4 November.** Bukti alur ini berupa laporan pemilik; agen tidak membaca inbox, header SMTP atau password. Perbaikan pesan akhir reset dan pengecekan email sudah dirilis; UI live menolak alamat sintetis yang tidak terdaftar tanpa pengiriman email. Pemilik sudah mengonfirmasi kartu sukses versi baru, login dan progres tetap sama setelah reset nyata. Konfirmasi signup masih menunggu uji tersendiri. [Review rilis](STAGING_AUTH_RECOVERY_CERT_REVIEW_V0.6.1.md) mencatat hasil dan batas bukti. Tidak ada upgrade paket, akun provider baru, atau pengiriman email oleh agen. Screenshot `artifacts/v061-smtp-prepared-unsaved.png` adalah bukti tahap persiapan lama, bukan status saat ini. Penempatan spam tidak disertifikasi.

## Jalur akun yang sudah ada

Zoho Mail mendokumentasikan SMTP untuk akun personal/free organization dan organisasi berbayar. Server berbeda menurut jenis akun dan pusat data; nilai dari halaman **Server Configuration Details** akun adalah acuan, bukan menebak dari alamat email. Zoho Mail Free juga mempunyai batas ketersediaan wilayah dan akses web-only yang harus dicocokkan dengan akun aktual.

Referensi: [SMTP Zoho Mail](https://www.zoho.com/mail/help/zoho-smtp.html), [jenis paket](https://www.zoho.com/mail/help/adminconsole/subscription.html).

| Pengaturan Supabase Custom SMTP | Nilai |
| --- | --- |
| Sender name | `NUSA` |
| Sender email | `hello@luksurireka.com` |
| SMTP username | `hello@luksurireka.com` disiapkan; alamat email lengkap |
| Host | `smtp.zoho.com`, tersimpan; autentikasi SMTP belum teruji |
| Port | `587`, tersimpan; konfigurasi TLS menurut dokumentasi Zoho |
| Password | Diisi pemilik langsung pada Supabase; tidak dibaca oleh agen |

Alamat From harus sesuai dengan alamat atau alias yang diizinkan oleh akun SMTP. Integrasi ini tidak memerlukan pemindahan domain website Vercel. Nama tampilan dapat menjadi `NUSA` sementara alamat pengirim tetap memakai domain perusahaan yang sudah ada.

Pemilik melakukan login, pembuatan App Password jika perlu, dan pengisian secret langsung. Jangan memasukkan password, recovery code, atau API key ke chat/source. Pemeriksaan agen cukup mencatat status koneksi dan field nonrahasia.

## Template dan verifikasi

Dashboard Supabase NUSA saat diperiksa meminta custom SMTP agar subject/body template dapat diedit pada paket Free. Menu alternatif menawarkan Pro untuk kustomisasi sambil tetap memakai layanan email Supabase. Bukti tampilan `artifacts/v061-supabase-email-plan-restriction.png`; tidak ada upgrade yang dijalankan.

Subject/body konfirmasi dan recovery dari [template NUSA](../deployments/supabase/email/README.md) sudah diterapkan dengan `{{ .ConfirmationURL }}`. Callback HTTPS yang sudah ada dipertahankan. Pemilik melanjutkan uji inbox dan recovery melalui `/id/account/forgot-password`, mengisi password baru sendiri, lalu memeriksa login dan karakter yang sama. Uji konfirmasi signup memerlukan alamat milik pemilik yang belum terkonfirmasi pada proyek ini; hasil recovery tidak otomatis membuktikan signup. Keberhasilan menyimpan setting atau render HTML belum membuktikan pesan masuk inbox atau password berhasil dipulihkan.

Pemilik sempat melaporkan halaman 404 saat uji recovery. Pembukaan langsung `https://nusa-staging.vercel.app/id/account/forgot-password` pada browser pemeriksaan menampilkan formulir, satu input email dan tombol Kirim email yang aktif. Pada percobaan berikutnya pemilik mengonfirmasi formulir terbuka dan email masuk. Penyebab 404 sebelumnya belum dipastikan; tidak ada perubahan kode atau deployment untuk rute ini. Bukti UI `artifacts/v061-forgot-password-live.png`; agen tidak mengirim email melalui formulir tersebut.

## Alternatif produk Zoho

ZeptoMail secara khusus menyediakan SMTP/API untuk email transaksional seperti verifikasi dan reset password. Harga resminya menawarkan kredit awal 10.000 email berlaku satu bulan; kredit berbayar memiliki masa berlaku enam bulan. Ini berbeda dari paket gratis SMTP berulang setiap bulan. Pemilihan ZeptoMail tidak otomatis membuat akun, membeli kredit, atau memberi Supabase akses kredensial.

Referensi: [Zoho ZeptoMail pricing](https://www.zoho.com/zeptomail/pricing.html), [SMTP ZeptoMail](https://www.zoho.com/cpaas/articles/smtp-configuration.html).
