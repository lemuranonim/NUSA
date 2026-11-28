# Fokus hasil tindakan

Permintaan pemain 11 November 2026: setelah menekan Daftar sebagai wakil warga, pesan syarat belum terpenuhi muncul jauh di atas tombol sehingga tidak terlihat. Perbaikan menempatkan fokus pada notifikasi hasil tindakan dan menggulirnya ke viewport bila diperlukan.

## Perubahan dan batas rilis

- Hook bersama digunakan oleh hasil tindakan Pemerintahan, Komunitas, Ekonomi, Pertanian, Beranda/Karakter, akun/login, pemulihan kata sandi, pemeriksaan operasi dan kegagalan Periksa hasil pada tindakan yang belum terkonfirmasi.
- Notifikasi menerima fokus programatis, penanda outline dan pengumuman semantik status/alert. Pesan sukses dan kegagalan memakai perilaku yang sama. Notifikasi yang sudah terlihat tidak menggeser halaman.
- Efek mengikuti hasil/node yang berubah. Penyegaran data berkala dan notice loading/koneksi latar belakang tidak mengambil fokus. Hasil identik dari percobaan ulang dapat menerima fokus kembali; retry keluar sesi pemulihan mempertahankan status sukses pembaruan password.
- Scroll menggunakan viewport yang terlihat ketika keyboard terbuka, membuka bagian awal pesan panjang, menghormati preferensi kurangi gerakan dan membatalkan fokus tertunda setelah notice diganti/halaman ditinggalkan.
- Rilis frontend saja ke Vercel nusa-staging pada team luksuri-reka. Tidak memerlukan Cloud Build, migrasi database, perubahan syarat jabatan, akses Auth, IAM, worker atau scheduler. Backend dibandingkan dengan manifest rilis fb4476ff2153cbd3. Rollback frontend ke dpl_CyZU2HjtyNX8Jn5UmNehSoku4Mn6.

## Verifikasi

Delapan tes baru memeriksa fokus/scroll di atas dan bawah viewport, notice terlihat/sticky, kurangi gerakan, pesan panjang, visual viewport, pembatalan dan node terlepas. Bersama tes pasar, proxy, Auth, realtime dan relasi: 50 tes lulus. Build produksi termasuk TypeScript lulus; pemeriksaan akhir dan bukti browser dicatat setelah rilis dalam artifacts/action-feedback-execution.json.

Uji browser menggunakan akun E2E khusus, tanpa mengubah akun utama atau password. Kasus wajib: kegagalan syarat jabatan dari tombol di bawah layar, percobaan identik berulang, fokus tidak diambil kembali oleh polling, serta tampilan ponsel/desktop Indonesia/Inggris. Persyaratan jabatan dan hasil API tetap sama.

## Hasil rilis

Deployment dpl_CAMKSoP2qZqQcLEY8Hb6fgrDZXwV Ready pada https://nusa-staging.vercel.app, fungsi dub1. Source 68d2219c5a2e9ad795910e4960401d86cb9d8b2d396957fbb78e628c4916dfd8: 73 file web dan 133 file API identik dengan baseline. Log build dan inspect terdapat pada artifacts/action-feedback-vercel-*.log.

Tujuh hasil tindakan benar-benar terfokus dan terlihat pada pemeriksaan DOM: kegagalan Pemerintahan, pengulangan identik, ponsel 390×844, desktop Inggris 1280×900, sukses Ikuti, sukses Berhenti mengikuti dan pemeriksaan akhir 684×884. Fokus pada select Kontestasi tetap sama setelah 6,2 detik polling. Relasi uji kembali ke status awal, akun E2E Farmer tetap sama, bahasa Indonesia dan viewport awal dipulihkan. Enam smoke check hosted lulus; jurnal, saldo, inventory dan pending outbox nol selisih.

Keterbatasan: pengujian ini memakai viewport browser, bukan perangkat fisik atau sesi pembaca layar. Masuk ulang mempertahankan karakter, tetapi pesan sukses login sementara pada implementasi akun yang sudah ada hilang saat identity remount; fokus pada pesan sukses khusus ini belum terbukti. Penanganan fokus berlaku ketika notifikasi hasil dirender dan tidak mengubah reset state antar identitas.

Bukti: artifacts/action-feedback-execution.json, artifacts/action-feedback-ui-check.json, artifacts/action-feedback-tests.log dan screenshot action-feedback-*.png.
