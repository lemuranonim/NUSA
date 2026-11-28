# Acuan gabungan blueprint Project NUSA

Ditinjau 7 November 2026. Pemilik menyatakan bahwa pembahasan dalam tiga chat berikut saling berhubungan. Catatan ini menyatukan arah desain dengan kondisi repository dan bukti rilis terakhir pada 5 November.

## Sumber dan perannya

| Sumber | Konteks yang digunakan |
| --- | --- |
| [Info Game Torn](https://chatgpt.com/c/6ae48f3d-c578-83ec-aa4a-7c13e853fc3a) | GDD dan arsitektur NUSA, milestone P01–P06, serta pengaitan modul gameplay ke fondasi bersama. Pembahasan terbaru menghubungkan studi Magic & Wires dan Lahan & Pertanian. |
| [Developer Magic Wires](https://chatgpt.com/c/6aeda103-ffac-83ec-894c-678ee10a84a9) | Studi Amati–Tiru–Modifikasi, gameplay berbasis menu, progresi, ekonomi dan komunitas. Pembahasan terbaru mengusulkan Agriculture System & Farming Economy sebagai v0.8. |
| [Buat Sites Project NUSA](https://chatgpt.com/c/6aeec5f7-6320-83ec-a972-72b0a2c2bb6d) | Studio blueprint untuk membandingkan desain, simulasi ilustratif, keputusan dan backlog. Jawaban terbaru menyatakan matriks ATM serta hubungan pertanian lintas sistem masih memerlukan perincian. |

Tautan Share yang diberikan pemilik adalah https://chatgpt.com/share/6aef2978-31bc-83ec-a1fb-8a41ed6f1b83. Pembacaan dilakukan melalui chat asli di aplikasi setelah akses Share gagal. Identitas snapshot Share belum dipetakan ke satu chat tertentu. Persetujuan pemilik untuk memakai ketiga chat menjadi dasar cakupan konsolidasi ini.

Pesan terbaru yang relevan pada ketiga chat telah dibaca. Pesan riset Magic & Wires yang panjang dibatasi oleh alat pada 20.000 karakter. Sumber GDD v0.7 yang lebih lengkap tersedia dalam `docs/sources/nusa-gdd-v0.7.share-verified.txt`. Status fitur game referensi eksternal memerlukan pemeriksaan sumber resminya saat dipakai sebagai fakta riset. Usulan v0.8 di bawah diperlakukan sebagai rancangan pengembangan NUSA.

## Dasar implementasi yang digunakan

NUSA menggunakan Next.js/TypeScript, Go modular monolith, PostgreSQL/Supabase Auth, ledger/inventory bersama, durable worker dan outbox. Perluasan gameplay memakai identitas actor, karakter, domisili dan ekonomi yang sudah terintegrasi.

`Info Game Torn` memuat urutan pembangunan P01–P06. Repository sudah memiliki implementasi alpha lintas milestone tersebut. Penilaian progres mengikuti kode dan bukti pengujian. Pernyataan konseptual dalam percakapan desain perlu diselaraskan dengan bukti implementasi.

Rilis terakhir yang tercatat memakai API `nusa-api-staging-00007-wzf` dan frontend `dpl_5XDxst8y7bTGMPMR847jeawjvvWq`. Bukti tersebut berasal dari pengujian 5 November. Pemeriksaan konsolidasi ini membaca kode dan catatan rilis.

| Sistem | Kondisi yang ditemukan | Kelanjutan desain |
| --- | --- | --- |
| Akun, karakter, domisili dan wilayah | Implementasi serta staging tersedia | Menggunakan identitas dan wilayah yang sama pada modul pertanian |
| Ekonomi dan perdagangan | Ledger, inventory, usaha, produksi, pasar regional dan pengiriman tersedia | Memasukkan benih, biaya usaha dan hasil panen ke aliran aset bersama |
| Pertanian pribadi | `life.jobs` menyediakan aktivitas `harvest`, 3 menit, 20 energi, batas 4 mulai per hari UTC, hasil GRAIN dan XP melalui worker | Merinci hak kelola lahan, petak, benih serta tahap tanam, tumbuh dan panen |
| Produksi agraris usaha | Resep GRAIN/VEGETABLE memakai kapasitas FARM_LAND wilayah, air, tenaga kerja dan upah | Memetakan kapasitas wilayah ke hak kelola dan produksi petak yang dapat diaudit |
| Progresi | XP karakter dan skill agriculture/trade/civic tersedia | Merinci mastery komoditas, spesialisasi dan pembukaan fasilitas |
| Sosial dan pemerintahan | Relasi, organisasi/koperasi, kegiatan, proposal dan proyek alpha tersedia | Menghubungkan kelompok tani, pasokan, pekerja dan irigasi ke domain yang sama |
| Studio blueprint | Chat Sites melaporkan publikasi privat dengan catatan keputusan dan backlog | Memakai konsolidasi spesifikasi sebagai bahan sinkronisasi studio |
| Operasi dan GM | Panel pembacaan operasi serta grant terpisah tersedia | Dashboard GM lengkap memerlukan cakupan fungsi dan hak akses tersendiri |

Rujukan kode utama adalah `apps/api/internal/life/service.go`, `apps/api/internal/life/queries.go`, `apps/api/internal/economy/production.go`, `apps/api/internal/economy/life_bridge.go` dan migrasi `006_unified_life.sql` serta `008_master_identity.sql`. Status acceptance lintas milestone terdapat pada [Status GDD v0.6](GDD_V0.6_STATUS.md).

## Rangkaian gameplay yang dituju

Hak kelola lahan → pilih petak dan komoditas → peroleh benih/input → tanam → pertumbuhan berdasarkan waktu server → panen → inventory → jual atau olah → tingkatkan keahlian dan kapasitas → terhubung ke pekerja, koperasi dan proyek wilayah.

Setiap aksi bernilai aset memakai validasi server, transaksi database dan idempotency. Identitas crop cycle serta bukti inventory/XP diperlukan agar retry, dua perangkat dan eksekusi worker memberikan hasil yang konsisten.

## Hasil eksekusi Agriculture Core, 9 November 2026

Pemilik menyetujui eksekusi paket pertama. [Spesifikasi Agriculture Core](AGRICULTURE_V0.8.md) menetapkan ruleset `0.8.0-agriculture.1`: gabah sebagai benih/hasil, maksimal tiga petak, sewa tujuh hari, pertumbuhan lima menit, serta integrasi inventory, energi, XP dan pasar yang tersedia. API dan UI Indonesia/Inggris sudah diimplementasikan. Pengujian lokal mencatat 81 tes backend dan 36 tes JavaScript lulus, termasuk replay, concurrency, kepemilikan dan konsistensi aset.

Migrasi `010_agriculture_core.sql` sudah diterapkan pada Supabase staging sesudah backup/restore rehearsal. Snapshot data lama sebelum/sesudah sama, dengan empat karakter dan supply 10.000.000 NUS. Pada 9 November, API `nusa-api-staging-00008-vpj` serta frontend `dpl_ENnU2KK1qgBuRw9XfNcL6RpVJfPP` berhasil dirilis pada domain staging yang sama. Satu Cloud Build digunakan; koreksi perkiraan hasil saat pertumbuhan hanya memerlukan rilis frontend tambahan.

Alur hosted dengan akun uji menyewa, membeli benih, menanam, menunggu lima menit asli, memanen 3 GRAIN/+15 XP sekali, dan menjual seluruh hasil. Replay serta akses petak akun lain diuji; verifikasi login baru lulus. Akun uji berbeda kemudian menjalankan tombol sewa, beli, tanam dan panen melalui UI; hasil dan XP bertahan setelah muat ulang. Viewport Indonesia/Inggris desktop dan ponsel diperiksa, dengan tes perangkat fisik tetap terpisah. Pemeriksaan akhir menunjukkan nol selisih aset dan worker sehat. Karakter utama tidak dipakai untuk tes. [Catatan rilis](STAGING_AGRICULTURE_REVIEW_V0.8.md) dan `artifacts/v08-agriculture-execution.json` memuat bukti serta batas penerimaan.

Sesudah persetujuan eksplisit pemilik, backup privat lokal terbaru dari 11 schema game berhasil dibuat dan direstore ke database sementara. Empat tabel pertanian tercakup, invariant hasil restore nol selisih, dan database sementara sudah dihapus. Pemeriksaan ini mencakup data/schema game; Supabase Auth, pemulihan izin cloud dan backup off-device tetap terpisah.

## Urutan pengembangan yang diusulkan

1. **Tutup spesifikasi Agriculture Core.** Tetapkan model hak kelola, petak, komoditas/benih awal, durasi, input, hasil, energi, sumber/sink NUS dan hubungan aktivitas panen yang sekarang. Rumus dan angka balancing dicatat dalam ruleset berversi.
2. **Bangun satu alur pertanian lengkap.** Pemain memperoleh hak kelola, menanam, keluar/masuk, memanen sekali dan menjual hasil melalui pasar yang tersedia. Siapkan migrasi tambahan, API, UI Indonesia/Inggris dan pengujian integritas alur tersebut.
3. **Tambahkan kenyamanan aksi.** Tanam/panen massal, estimasi hasil, status siap panen dan umpan balik cepat. Tetapkan kontrak kegagalan dan hasil per petak sebelum aksi massal diterapkan. Pembelian benih otomatis mengikuti ketersediaan sumber benih dan aturan batas belanja.
4. **Perluas progresi dan hubungan usaha.** Mastery komoditas, alat, gudang, spesialisasi dan kontrak pasokan mengikuti hasil balancing alur pertama.
5. **Perluas sandbox pertanian.** Sewa lahan, pekerja, kelompok tani, koperasi, musim dan kebijakan/irigasi dihubungkan ke sistem ekonomi, social dan governance yang tersedia.

Penamaan v0.8 berasal dari usulan chat riset. Pengesahan versi final mengikuti spesifikasi yang telah dikonsolidasikan. Gate v0.6.1 yang masih terbuka mengikuti [catatan stabilisasi](STABILIZATION_V0.6.1.md), termasuk signup confirmation, target performa menyeluruh, beban/soak dan kebutuhan operasional.

## Keputusan yang perlu dimuat dalam spesifikasi pertanian

- Bentuk hak kelola awal, alokasi petak, kapasitas regional dan masa berlaku sewa.
- Komoditas awal, sumber benih, satuan inventory dan pemetaan hasil ke GRAIN/VEGETABLE yang tersedia.
- Biaya dan energi pada tanam, rawat dan panen, serta hubungan dengan satu aktivitas tenaga pribadi aktif.
- Durasi server, aturan tanaman ketika pemain offline, dampak musim/air dan waktu habis hak kelola.
- Kebijakan hasil dan XP, bukti panen sekali, rollback serta perilaku retry/concurrency.
- Batas dan perilaku pembelian otomatis, termasuk otorisasi pemain dan anggaran per periode.
- Pengalaman pemain baru dan cara menjelaskan hubungan lahan, usaha, karakter serta pasar.

Urutan di atas tetap menjadi peta perluasan. Perincian angka, model database dan kontrak API untuk paket pertama kini tercatat pada spesifikasi Agriculture Core. Aksi massal, mastery, alat, pekerja dan musim mengikuti tahap pengembangan berikutnya.
