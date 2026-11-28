# Review GDD v0.7 dan arah Game Master

Pemeriksaan 3 November 2026. Sumber: [percakapan Share](https://chatgpt.com/share/6ae73ea2-8824-83ec-bfbe-800bbd9d19fe?ogimg=plain), bagian **MVP Implementation Specification & Sprint 01**, termasuk kelanjutan teknis dan backlog P01-01–P01-10. Salinan sumber publik yang baru diambil: [nusa-gdd-v0.7.share-verified.txt](sources/nusa-gdd-v0.7.share-verified.txt). Pembaca web tidak menampilkan isi dan browser lokal tidak tersedia; sumber berhasil dibaca melalui HTTP publik 200 dan decoding string JSON sebagai data, tanpa menjalankan script halaman.

Ini review dokumen dan kode/bukti yang tersedia. Tidak menjalankan pengujian gameplay baru, deployment, migrasi, seed, reset, atau pemberian akses operator.

## Arti v0.7 terhadap aplikasi sekarang

Nomor v0.7 adalah versi spesifikasi desain. Cakupannya adalah fondasi P01 untuk proyek yang belum memiliki gameplay ekonomi, sosial, dan pemerintahan aktif. Aplikasi NUSA sekarang sudah mempunyai fondasi tersebut beserta alpha lintas domain dan staging hosted. Karena itu, dokumen ini menjadi acuan kesesuaian dan sisa pekerjaan, bukan instruksi mengganti dunia yang sudah dimainkan dengan database kosong.

| Backlog sumber | Kondisi implementasi yang tersedia | Tindak lanjut |
| --- | --- | --- |
| P01-01 Repository & Development Environment | Workspace Go/Next.js, lockfiles dan tooling lokal tersedia. Backend berada di `apps/api`. PostgreSQL lokal memakai cluster proyek, bukan stack Supabase CLI/Docker dalam contoh. GitHub CI masih berupa konfigurasi source. | Putuskan kebutuhan sandbox Supabase lokal dan aktivasi Git/CI; perubahan struktur folder bukan syarat mengulang domain yang sudah berjalan. |
| P01-02 Database Foundation | World, Region, `core.actors`, `game.characters` dan `social.residencies` tersedia melalui migrasi 001–009. XP/keahlian tetap memiliki sumber otoritatif di lapisan life. | Petakan schema aktual ke kontrak P01; contoh `CREATE TABLE` tidak dapat diterapkan ulang sebagai migrasi dunia aktif. |
| P01-03 NUSA Alpha Seed | Hierarki dan empat permukiman/10.100 NPC sudah tersedia di staging. Dunia memiliki tick dan aktivitas persisten. | Pertahankan identitas, epoch, ruleset dan state aktual. Contoh world paused/tick 0 berlaku untuk fondasi kosong. |
| P01-04 JWT Authentication Middleware | Supabase JWT, pemetaan identitas, serta pemeriksaan signature/issuer/audience/expiry tersedia dan memiliki bukti pengujian. | Lengkapi verifikasi email konfirmasi dan recovery nyata pada alur pengguna. |
| P01-05 Character Creation API | Payload `world_code`, `display_name`, `residence_region_code`, transaksi atomik dan idempotency tersedia. Alur tiga akun hosted sudah dijalankan. | Cocokkan seluruh acceptance P01 secara eksplisit; tidak membuat ulang karakter yang sudah ada. |
| P01-06 World Read API | Pembacaan world/hierarki/region dan atlas tersedia. | Bandingkan satu per satu URL, bentuk respons dan halaman detail wilayah yang diminta spesifikasi dengan OpenAPI serta UI aktual. |
| P01-07 Next.js Onboarding | Login/register, karakter dan domisili tersedia melalui panel akun serta route terkait. | Pengujian email dan lintas gawai terstruktur masih perlu ditutup. |
| P01-08 Dashboard & Localization | Dashboard dan `/id`/`/en` tersedia; panduan pemain ID/EN sudah ditayangkan pada 3 November. | Cocokkan route dan keadaan awal pengguna dengan acceptance P01, sambil mempertahankan gameplay aktif. |
| P01-09 Integration Testing | Bukti regresi terbaru mencakup 69 test PostgreSQL tingkat atas dan alur hosted lintas domain. | Pemetaan hasil terhadap P01-001–P01-015 belum disertifikasi seluruhnya. Bukti lokal tidak menggantikan email, gawai fisik, atau pengujian hosted. |
| P01-10 Staging Deployment | Vercel, private Cloud Run/WIF, Supabase dan worker otomatis sudah aktif. | Penutupan performa, load/soak dan operasi rilis mengikuti [status v0.6](GDD_V0.6_STATUS.md). |

Contoh source memulai dunia paused, mematikan fitur ekonomi/sosial/governance dan menyediakan perintah reset untuk pengembangan kosong. Keadaan itu tidak diterapkan pada dunia aktif. Pergantian migration runner, folder backend, atau penambahan sandbox perlu rencana kompatibilitas tersendiri.

## Fondasi Game Master yang sudah ada

`/id/operations` dan `/en/operations` menyediakan panel kesehatan antrean/worker melalui `/v1/admin/operations`. Panel melaporkan job jatuh tempo, keterlambatan, event tertunda, lease kedaluwarsa, kegagalan terminal, koneksi database, dan ringkasan antrean.

Akses memerlukan `operations.read` pada `core.operator_grants` dan diperiksa di backend. Karakter pemain atau jabatan pemerintahan tidak memberikan hak operator. Bukti hosted sebelumnya menolak ketiga akun uji untuk operasi operator. Review ini tidak memberikan hak baru pada akun mana pun.

Kode terkait: [panel](../apps/web/components/operations-panel.tsx), [handler dan pemeriksaan izin](../apps/api/internal/platform/runtime/http.go), [status worker](../apps/api/internal/ops/status.go), [runbook](runbooks/OPERATIONS_V0.6.md).

## Usulan cakupan GM berikutnya

Dashboard GM lengkap belum dirinci dalam v0.7 yang diperiksa. Pengembangan berikut adalah **usulan**, belum diimplementasikan atau dianggap acceptance sumber:

| Area | Cakupan yang dapat dirancang |
| --- | --- |
| World Operations | Ringkasan dunia, tick, kesehatan worker, antrean dan insiden. |
| Player Support & Moderation | Pencarian karakter, laporan pemain, penanganan kasus dan sanksi sesuai kewenangan. |
| Economy Inspector | Audit supply NUS, ledger, inventory, escrow, pasar dan transaksi yang memerlukan investigasi. |
| Events & Rules | Jadwal kegiatan/event dan konfigurasi balancing berversi, lengkap dengan histori perubahan. |
| Audit & Access | Riwayat tindakan GM, alasan tindakan dan pembagian izin pemantauan, moderasi, serta operasi. |

UI GM menggunakan API/backend yang sama dengan izin terpisah. Mutasi tetap melewati validasi domain dan audit. Koreksi NUS/barang perlu transaksi koreksi dengan sumber, tujuan dan bukti; perubahan saldo atau stock langsung akan merusak integritas ledger/inventory. Kontrol world dan job harus menjelaskan efek serta tetap mempertahankan idempotency. Penyediaan akun/izin GM adalah tahap aktivasi terpisah setelah cakupan disepakati.

Urutan yang disarankan: v0.6.1 menutup gate operasional dan memperkuat pemantauan dasar, kemudian pekerjaan lanjutan memetakan acceptance v0.7 dan mengembangkan GM secara bertahap. Karakter, saldo, inventory, domisili dan histori dunia aktif tetap berkesinambungan.

Referensi status: [GDD v0.6](GDD_V0.6_STATUS.md), [E2E hosted](HOSTED_E2E_EXECUTION_V0.6.md), [arsitektur aktual](MASTER_ARCHITECTURE_V0.6.md), [rilis panduan](../artifacts/player-guide-release-2026-11-03.json).
