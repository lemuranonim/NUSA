# Pelaksanaan E2E hosted v0.6

Target: `https://nusa-staging.vercel.app`, Supabase `hedaedikezigythywwsj`. Pemilik menyetujui **“Setujui tiga akun uji dan E2E”** sesuai `docs/STAGING_E2E_REVIEW_V0.6.md`. Akun uji dibuat melalui admin UI dengan konfirmasi per akun, tanpa email atau key baru. Password awal lokal hanya dikirim ke Supabase; runner menggunakan login pemain biasa dan sign-out scope local.

Run ID: `261102-54caba65`. Deadline dan mutasi menggunakan server hosted. Semua waktu pada tabel memakai **Asia/Bangkok (UTC+7)**, tanggal 2 November 2026.

| Tahap | Status | Bukti |
| --- | --- | --- |
| Tiga akun khusus uji | Selesai | Ketiga identitas terlihat di Supabase; login dan verifikasi `/auth/v1/user` sukses |
| Karakter Sumberjati | Lulus | Tiga actor baru melalui `/v1/characters`; dibaca kembali dengan identitas masing-masing |
| Kerja/upah dan replay | Lulus | Upah 50 NUS dan tepat satu jurnal EMPLOYMENT_WAGE; replay receipt sama, saldo tidak bertambah lagi |
| Produksi GRAIN | Lulus | Batch selesai melalui worker otomatis, output 3 GRAIN, wage 5 NUS; pembelian input inventory tetap celah acceptance |
| Perdagangan GRAIN | Lulus | Pembeli kedua menerima 3 GRAIN dan membayar 3 NUS melalui order book; output bisnis terjual seluruhnya |
| Koperasi/mandat/proposal | Lulus | Tiga anggota aktif, kontribusi 100 NUS, dua suara, anggota ketiga meneruskan mandat; proposal disetujui prosedur NPC |
| Procurement | Lulus | 30 LUMBER ×20 NUS dan 15 TOOLS ×45 NUS diterima/dibayar; materials_consumed=true, labor 70, wage 350 NUS, ceiling 40.000 NUS |
| Konstruksi/efek dunia | Lulus | Worker otomatis menyelesaikan proyek 23:08:03, 45,439 detik setelah finish_at 23:07:18; public services 55→60, infrastructure 45→46 |
| Pembayaran/refund proyek | Lulus | Material 1.275 + labor 350 = 1.625 NUS; refund 38.375 tepat satu jurnal, commitment settled, escrow/remaining nol |
| Replay mandat | Lulus | HTTP replay dengan key sama mengembalikan receipt yang sama; kedua indikator tidak bertambah lagi |
| Dashboard/histori/API/UI | Lulus pada browser IAB dan API | Karakter yang sama, kas/proyek/koperasi terlihat; tepat satu event completion, dashboard/features benar. UI fisik lintas gawai tetap gate terpisah |

Pemeriksaan batas akses hosted lulus: ketiga akun mendapat 403 untuk operasi operator, wallet hanya berisi actor milik sendiri, produksi Farmer terlihat oleh pemilik tetapi mendapat 404 dari dua akun lain. Login baru ke Supabase mengembalikan actor/karakter yang sama. Ini bukti sesi/provider/API, bukan sertifikasi browser fisik lintas gawai. Farmer memiliki 12 XP, 75 energi tersimpan dan cash 950 setelah modal bisnis/registrasi; Neighbor/Member masing-masing cash 2.000.

Baseline baca berurutan dari jaringan operator selesai: 80 request dengan tiga akun terverifikasi, 20 sampel per route. P95 karakter 594 ms, dashboard 1.377 ms, ekonomi 1.737 ms, region 813 ms. Target <500 ms belum tercapai pada pengamatan ini. Ini bukan beban 50–100 pemain atau server-only timing. Konfigurasi API/frontend/region tidak diubah saat E2E; optimasi dipisahkan dari pembuktian alur game yang sedang berjalan.

Actor uji:

- Farmer: `fa382810-7b22-5eda-bbc7-390a052f6c2d`
- Neighbor: `968279b8-067e-54df-b33c-5b94bf78569b`
- Member: `d65fbce1-29ca-5945-946b-268e62486e55`

Audit setelah karakter/pekerjaan: unbalanced journals, balance mismatches dan inventory mismatches nol. Audit worker 21:37 menunjukkan supply tetap 10.000.000 NUS, tick 3, due jobs nol, tidak ada lease kedaluwarsa/kegagalan terminal, kedua outbox kosong. Satu scheduled action pending memiliki due time di masa depan; ini bukan keterlambatan.

Bukti awal: `artifacts/v06-e2e-accounts-created.png`, `artifacts/v06-hosted-e2e-2026-11-02T14-35-36-696Z.json` dan `artifacts/v06-staging-worker-audit-2026-11-02T14-37-37-982657+00-00.json`. Checkpoint privat tetap `.data/staging-e2e/checkpoint.json`. Tidak ada reset atau edit SQL state game.

Bukti tahap upah/batas akses/performa: `artifacts/v06-hosted-e2e-2026-11-02T14-41-12-613Z.json`, `artifacts/v06-hosted-e2e-boundaries-2026-11-02T14-45-10-764Z.json`, `artifacts/v06-hosted-e2e-read-baseline-2026-11-02T14-50-35-656Z.json`.

Bukti produksi/perdagangan/koperasi/proyek: `artifacts/v06-hosted-e2e-2026-11-02T15-02-21-518Z.json` dan `artifacts/v06-hosted-e2e-2026-11-02T15-15-01-928Z.json`. Proyek `9e5a2369-f935-51ba-bf61-444aade1289c`, procurement closed 22:06:30, construction finish 23:07:18, completed_at 23:08:03. Baseline public services dan infrastructure dicatat sebelum completion; manfaat dan replay mandat tanpa efek ganda telah diverifikasi. Tidak ada perubahan konfigurasi/deployment selama alur ini.

Kandidat perbaikan pembacaan energi serta pengurangan query dashboard/roundtrip ekonomi disiapkan dan diuji **lokal saja**, belum diterapkan ke layanan yang sedang menjalani E2E. Regresi PostgreSQL 69 test, vet dan cross-build API/worker lulus. Perbandingan SELECT-only ke Supabase dicatat terpisah dalam `docs/HOSTED_PERFORMANCE_FINDINGS_V0.6.md`; bukan bukti target HTTP hosted sudah tercapai.

Verifikasi UI hosted dilakukan dalam tab agent yang sebelumnya guest; tidak mengganti sesi utama. Akun Farmer masuk lewat form resmi menggunakan password uji yang sudah disetujui; tidak membaca token browser atau menampilkan password. Karakter yang dibuat lewat API langsung terbaca pada UI tanpa membuat karakter lain. Halaman pemerintahan menunjukkan Fasilitas pasar/Disetujui, tiga suara, 30 Kayu ×20 dan 15 Peralatan ×45 berstatus Dibayar, komitmen anggaran 38.725 NUS dan realisasi 1.275 NUS selama konstruksi. Setelah completion, status Selesai, realisasi 1.625 dan komitmen nol terlihat; histori menunjukkan verifikasi dan manfaat diterapkan. Halaman Dunia menunjukkan infrastructure46/public services60; Komunitas memperlihatkan tiga anggota aktif, kas100 dan mandat Dilaksanakan. UI ini dapat memperbarui Activity melalui jalur resmi; itu bukan manipulasi SQL manual. Logout scope local telah dikonfirmasi dengan formulir Masuk kembali; input dikosongkan, tidak ada sesi test ditinggalkan. Tidak disebut sebagai tes gawai fisik.

## Hasil akhir alur yang disetujui

Runner berakhir `core_journey_completed_with_acceptance_gaps`, `gdd_complete:false`. Seluruh command alur yang disetujui selesai dengan deadline asli dan checkpoint yang sama. Pembuatan akun tidak diulang; main character dan dunia lokal dipertahankan. Tiga akun uji tetap ada sesuai persetujuan.

- `artifacts/v06-hosted-e2e-2026-11-02T16-09-03-338Z.json`: seluruh check alur inti passed, selain pembelian input GRAIN yang secara eksplisit belum diimplementasikan; replay mandate tidak mengulang manfaat. Unbalanced journals, balance mismatches, inventory mismatches dan pending outbox semuanya0.
- `artifacts/v06-hosted-e2e-project-audit-2026-11-02T16-09-41-278142+00-00.json`: audit supplemental SELECT-only. Scheduled action completed, attempt_count1, completion lag45,438848 detik, tepat satu completion event, satu labor journal350 dan satu refund journal38.375. Dua kontrak material diterima/dibayar total1.275; commitment settled/spent1.625/remaining0 dan escrow0.
- `artifacts/v06-staging-worker-audit-2026-11-02T16-09-44-783499+00-00.json`: due jobs0, expired leases0, terminal failures0, kedua outbox0, supply10.000.000 NUS; satu job pending memiliki deadline masa depan. Bukti ini bukan sertifikasi load/soak atau semua action selalu <90detik.
- UI: `artifacts/v06-hosted-e2e-project-completed-ui.png`, `artifacts/v06-hosted-e2e-world-before-ui.png`, `artifacts/v06-hosted-e2e-world-after-ui.png`, `artifacts/v06-hosted-e2e-cooperative-ui.png`.

Status keseluruhan: **alur inti hosted sampai fasilitas selesai terverifikasi; seluruh acceptance E2E/GDD belum lengkap**. Input GRAIN yang dibeli, uji gawai fisik, performa/soak, Private Broadcast, simulasi lanjutan dan operasi rilis tetap terbuka. Jangan reset checkpoint, mengulang provisioning atau menjalankan kembali alur hanya untuk mengulang bukti yang sudah lulus. Setelah E2E selesai, pemilik memberikan persetujuan terpisah untuk satu build dan update API. Optimasi read model kini aktif pada revision `00003-rqm`; audit sesudah rollout memastikan manfaat tetap 46/60, completion/labor/refund masing-masing sekali dan supply tetap 10.000.000 NUS. [Hasil rollout dan pengukuran](STAGING_READ_MODEL_REVIEW_V0.6.md).
