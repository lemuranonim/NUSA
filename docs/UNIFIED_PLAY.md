# NUSA v0.5.2 — Satu alur permainan

Permintaan integrasi: menggabungkan demo dan dunia utama agar seluruh fitur berjalan berkesinambungan. Ini kelanjutan implementasi alpha v0.5, bukan blueprint v0.6 atau deployment publik.

## Satu tempat memulai

`/` menjadi beranda permainan: karakter, aktivitas harian, pekerjaan yang berjalan, inventory, kegiatan lingkungan, organisasi dan jejak pengalaman. `/character` menampilkan detail perjalanan; `/world` menyimpan atlas dan simulasi dunia. `/economy`, `/community`, `/governance` tetap mempunyai URL untuk tautan langsung, tetapi berada dalam layout aplikasi yang sama.

Sidebar, identitas, dompet, energi, bahasa dan wilayah kunjungan dipertahankan oleh layout Next.js saat navigasi. Link antarhalaman memakai client navigation. Penanda aktivitas yang sedang berjalan terlihat pada semua halaman. Pergantian wilayah kunjungan memengaruhi atlas, pasar, governance dan feed wilayah; tidak mengubah domisili. Ruang RT/RW, eligibility kerja dan kegiatan tetap mengikuti domisili sah.

Beranda menghubungkan langkah berikutnya: panen → inventory/pasar, hasil usaha → koperasi/kegiatan, gagasan komunitas → musyawarah. Tautan organisasi membuka detail organisasi terkait; tautan kegiatan membuka tab kegiatan; tautan panen memilih komoditas GRAIN. Notifikasi dan bukti reputasi mengarah ke ruang karakter yang sama.

## Pemetaan fitur lama

| Fitur demo v0.1          | Alur aktif                                                                                   |
| ------------------------ | -------------------------------------------------------------------------------------------- |
| Membuat karakter         | Satu onboarding beranda, aktor `economy.actors` dan sesi bersama `/v1`                       |
| Energi, XP, level, skill | `life.profiles`, regenerasi server, bukti pengalaman dan halaman karakter                    |
| Bertani/panen            | Job pribadi persisten, konsumsi air wilayah, output GRAIN ke inventory ekonomi               |
| Kontrak kerja berulang   | Kontrak ekonomi dengan energi, payroll, XP dan reputasi dari bukti selesai                  |
| Belajar                  | Job dua menit, tuition ledger dan kenaikan keahlian setelah selesai                          |
| Gotong royong            | Kegiatan komunitas v0.5; daftar, tenaga/barang/dana, target bersama dan reward terverifikasi |
| Pasar/lapak              | Order book ekonomi: reservasi, partial fill, cancel, fee, ledger dan inventory yang sama     |
| Koperasi/simpanan        | Organisasi, kas terpisah, keanggotaan, mandat anggota, pasar dan shipment koperasi           |
| Post/feed                | Ruang RT/RW/wilayah, organisasi dan DM berizin; block/report/translation                     |
| Usulan/dukungan warga    | Musyawarah resmi, komentar, peninjau berwenang dan pengadaan proyek                          |
| Dewan/pemilu             | Jabatan BPD, candidacy/ballot, pemilu privat dan siklus pemerintahan v0.4                    |
| Cuaca/tick/dunia         | Kalender dan cohort world utama; worker, pasar, NPC, pembangunan dan indikator berkelanjutan |

Aturan instan/akselerasi v0.1 diganti prosedur dunia utama. Tidak ada tombol panen yang menambahkan barang tanpa sumber, transfer upah tanpa payer, simpanan yang masuk dompet pribadi pengurus, atau suara pemerintah yang diberikan oleh peran organisasi.

## Aturan kehidupan karakter

Integrasi awal memakai migration `006_unified_life.sql`. Perubahan kerja berulang memakai ruleset ekonomi `0.5.2-work.1`, kehidupan `0.5.2-life.1` dan migration tambahan `007_repeatable_work.sql`. Migration 001–006 dan ruleset lama tetap immutable. Aktivasi penerus dilakukan dalam transaksi world tanpa mengganti saldo, kontrak atau epoch. Lihat [aturan kerja dan energi](WORK_ENERGY.md).

| Aktivitas          | Energi | Waktu nyata                        | Hasil                                                                                             |
| ------------------ | -----: | ---------------------------------- | ------------------------------------------------------------------------------------------------- |
| Panen pribadi      |     20 | 180 detik                          | GRAIN dari kondisi soil/cuaca/infrastruktur, +15 XP, agriculture +1                               |
| Belajar            |     10 | 120 detik                          | Tuition 30 NUS ke household wilayah; +20 XP, keahlian pilihan +2                                  |
| Kontrak ekonomi    |     25 | Sesuai kontrak ekonomi (300 detik) | Payroll existing +12 XP, trade +1; reputasi ekonomi mengikuti bukti payroll                       |
| Tenaga komunitas   |     15 | Sesuai kegiatan (120 detik/job)    | Lima poin tenaga; +10 XP/civic +1 jika kegiatan berhasil; reputasi tetap melalui verifikasi event |
| Padat karya publik |     25 | Sesuai kebijakan governance        | Upah existing; +10 XP/civic +1 setelah dibayar                                                    |

Energi maksimum 100, pulih lima poin/menit menurut jam server dengan sisa menit dipertahankan. Pemulihan dijeda selama kontrak kerja ekonomi; interval kontrak tetap diperhitungkan setelah offline/restart. Kerja dapat diulang setelah selesai tanpa jeda 24 jam jika energi, dana pemberi kerja dan kapasitas cukup. Kontrak sebelum aktivasi aturan baru mempertahankan pemulihan lama. Level adalah `1 + floor(XP/100)`. Skill maksimum 100; XP maksimum 1.000.000. Panen maksimum empat kali per hari UTC, mengurangi tiga unit WATER saat job dibuat dan menyimpan hasil yang sudah dihitung. Bonus agriculture pada panen dibatasi dua unit. Stock dikreditkan setelah deadline dengan inventory movement, bukan dari client. Tujuan inventory tetap wilayah tempat job dimulai meskipun pemain kemudian pindah domisili.

Satu aktivitas tenaga pribadi pada satu waktu berlaku lintas panen, belajar, kontrak kerja, padat karya dan tenaga komunitas. Pengelolaan usaha/produksi oleh karyawan, order pasar, percakapan dan musyawarah tetap dapat dilakukan. Energi dikurangi dalam transaksi domain yang memulai aktivitas; kekurangan dana/resource/eligibility mengembalikan seluruh transaksi. Job yang sudah berjalan tetap selesai setelah restart. Aktivitas sebelum aktivasi lapisan kehidupan tidak memberikan XP baru secara retroaktif tanpa cost/source record.

XP berbeda dari reputasi. Belajar dan panen tidak meningkatkan reputasi sosial secara otomatis. Worker memeriksa payroll/kontribusi selesai untuk sumber lintas modul; unique source/actor mencegah satu aktivitas dihitung dua kali. Tidak ada endpoint untuk menetapkan XP, skill, energi, output atau saldo dari client.

Level yang dibaca governance dan syarat pencalonan/kursi BPD memakai level XP karakter yang sama. Persyaratan v0.4 tetap berlaku (termasuk minimum level lima); domisili, keaktifan, reputasi dan konflik jabatan tetap diperiksa. Masa tugas yang sudah diberikan tidak dihapus. Dunia/fixture tanpa profil kehidupan mempertahankan fallback level governance lama.

## Pengalaman karakter demo

Save `.data/world.json` dan `.data/session.key` tetap disimpan, tidak dihapus atau ditimpa. Backend demo tidak lagi dimulai launcher, sehingga dunia prototipe berhenti menghasilkan tick/uang/barang terpisah. `/demo` mengarahkan ke `/`; `/api/*` lama mendapat HTTP 410 dari backend utama. Source/test engine lama tetap tersedia sebagai arsip pengembangan.

Pemilik cookie demo yang masih sah dapat menghubungkan pengalaman melalui tombol **Hubungkan pengalaman** di beranda. Backend memverifikasi signature dan expiry cookie lama dengan secret lokal, membaca karakter hanya dari arsip server, lalu membuat tautan unik legacy ID → aktor utama. Aktor tujuan dan legacy ID masing-masing hanya boleh dihubungkan sekali. Tautan menyimpan nama lama, hash arsip dan waktu. Permintaan client tidak dapat memilih ID karakter legacy atau mengirim nilai XP/skill.

XP/skill memakai nilai maksimum antara progres utama dan arsip, bukan penjumlahan berulang. Nama/domisili/akun utama dipertahankan. Energi menggunakan clock baru. **Saldo, inventory, organisasi, jabatan, proyek dan ballot prototipe tidak disalin**: ekonomi v0.1 mencetak starter/hasil dengan aturan dan komoditas berbeda, sementara dunia utama mempunyai supply tetap, ledger dan prosedur governance. Riwayat lama tetap di arsip; fitur padanannya dilanjutkan melalui domain utama. Import tidak memberikan uang, barang, reputasi, kursi atau suara tambahan.

Bridge arsip hanya aktif pada mode lokal. Sesi demo kedaluwarsa tidak dapat diklaim dengan sekadar nama; recovery operator belum tersedia. Penyambungan Supabase/SSO produksi tetap pekerjaan terpisah.

## Transaksi, sesi dan UI

Semua writer memakai lock world dan boundary idempotency ekonomi yang sama. Cost energi, resource, tuition, job, inventory movement dan experience proof disimpan di PostgreSQL. Profil hanya untuk aktor player; job dan catatan bukti mempunyai guard/append-only, FK antar-world, RLS dan revoked client grants.

Endpoint baru:

- `GET /v1/life`: read model karakter dan keterkaitan lintas domain; hanya sesi/karakter aktif.
- `POST /v1/life/activities`: `kind=harvest` atau `kind=learn` dan `skill=agriculture|trade|civic`.
- `POST /v1/life/legacy`: menghubungkan pengalaman pemilik cookie demo sah, tanpa parameter identitas dari client.

Mutasi menggunakan cookie HttpOnly, Origin lokal, JSON, CSRF, idempotency key dan body limit 16 KiB. GET life menggunakan repeatable-read; sesi aktif menyiapkan/memulihkan profil serta energi sebelum snapshot. Client menggunakan penanda server dan polling untuk hasil, bukan memberi reward sendiri.

Semua modul memakai jalur mutasi UI bersama. Jika transport gagal, key/body/path disimpan agar pemeriksaan ulang tidak menggandakan aksi. Pending action terikat ke aktor dan tidak diterapkan ke karakter lain. Snapshot karakter lama dibuang saat aktor sesi berubah; koneksi gagal menahan mutasi. Scope API/governance/community tetap diperiksa backend meskipun navigasi sudah menjadi satu.

## Batas

Tetap alpha lokal di komputer ini. Tidak menambahkan public hosting, login produksi, recovery, anti multi-account atau server 24/7. Auth/Supabase Broadcast, machine translation, lifecycle pembubaran organisasi dan sanksi/appeal reputasi tetap mempunyai batas yang dijelaskan pada spesifikasi v0.5. Kehidupan pribadi ini memakai parameter alpha dan memerlukan playtest ekonomi jangka panjang. Lihat [verifikasi](VERIFICATION_UNIFIED.md).
