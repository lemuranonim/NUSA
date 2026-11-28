# NUSA Governance v0.4 — Implementasi alpha lokal

Acuan: [GDD dalam share terbaru](https://chatgpt.com/share/6ae586c9-646c-83ec-8ee8-e1aa1651fc0b), seluruh bagian v0.4 tersimpan di [sumber](sources/nusa-gdd-v0.4.rendered.txt). Halaman `/governance`; backend `internal/governance`; migration `003_governance.sql` dan tambahan scope camat `004_district_oversight.sql`. Migration yang sudah diterapkan dan ruleset ekonomi lama dipertahankan.

## G01 — Jabatan dan kewenangan

Tiga desa memiliki KADES, tiga kursi BPD, dan bendahara terpisah. Puspasari memiliki LURAH dan bendahara. Camat/regent mempunyai scope pengawasan yang didelegasikan secara eksplisit. Total 20 kursi. Satu holder aktif per kursi; satu jabatan major aktif per aktor. Database memvalidasi jenis wilayah, jumlah kursi, jenis holder dan flag major. Seluruh pemeriksaan memakai world, region, permission, status, waktu mulai/berakhir, suspension dan aktivitas.

Warga alpha yang memenuhi syarat dapat menggantikan kursi BPD NPC melalui `council/apply`. Ini jalur perwakilan alpha yang diumumkan, bukan pemilihan kepala desa. Bendahara dan pengawas tetap NPC dalam seed. Pejabat pemain memperoleh kontrol sesuai izin aktual; pemilik usaha tetap memakai layanan ekonomi untuk pasokan.

## G02 — Musyawarah

Usulan berasal dari penduduk setempat. Tiga kursi peninjau disnapshot per proposal: BPD desa; lurah/camat/regent untuk kelurahan. Warga dapat memberi komentar. Pengusul tidak dapat memberi keputusan atas proposal sendiri. Satu vote per kursi dan per aktor, append-only. Setelah jendela 30 detik, NPC memberikan keputusan berdasarkan kondisi wilayah. Kuorum dua; mayoritas suara yang masuk; imbang/tidak kuorum ditunda 30 detik. Maksimum 20 usulan/aktor/24 jam nyata.

## G03 — Anggaran dan uang publik

Lima bidang: infrastruktur, pengembangan ekonomi, pelayanan publik, administrasi, darurat. Pagu, realisasi dan komitmen tersimpan terpisah; kas/escrow berasal dari double-entry ledger. Revisi baru memerlukan kepala berwenang dan persetujuan musyawarah; versi lama menjadi arsip. Pagu tidak boleh kurang dari kewajiban, atau lebih dari kas + belanja + komitmen. Komitmen aktif dipindah ke revisi baru tanpa hilangnya tautan baris asal. Persetujuan tidak mint uang.

Aktivasi mengimpor kewajiban proyek v0.3; callback settlement menyelaraskan budget governance ketika proyek lama selesai. Endpoint jalan pintas proyek v0.3 menolak usulan baru setelah governance aktif. Treasury dan bisnis bukan saldo pribadi pemegang jabatan.

## G04 — Proyek dan kebijakan

| Template | Plafon NUS | Kayu | Tools | Labor | Upah NUS | Manfaat setelah verifikasi |
|---|---:|---:|---:|---:|---:|---|
| ROAD_UPGRADE | 50.000 | 40 | 20 | 80 | 400 | Kondisi rute +10, infrastruktur wilayah +2 |
| IRRIGATION | 30.000 | 30 | 10 | 60 | 300 | Kapasitas air +100, regenerasi +5, infrastruktur +1 |
| MARKET_FACILITY | 40.000 | 30 | 15 | 70 | 350 | Pelayanan +5, infrastruktur +1 |

Urutan: usulan → musyawarah → otorisasi kepala → komitmen/escrow → pengadaan 60 detik → material diterima → pembayaran bendahara → konsumsi material/labor → konstruksi satu jam → verifikasi pengawas → settlement/upah/pengembalian sisa → manfaat dunia. Kepala tidak mengotorisasi proyek yang ia usulkan sendiri. Pemeriksa, kepala, dan pembayar dipisahkan. Konstruksi tidak maju bila material/labor belum cukup; tender tanpa pasokan diperpanjang.

Pasokan harus tersedia dan dicadangkan melalui Inventory Service. Produsen NPC juga memakai stock nyata; ask mereka dapat dilepas untuk tender. Harga terendah, lalu sequence masuk menentukan pemenang per komoditas. Proposal author, reviewer, authorizer, payer dan kepemilikan 30 hari diperiksa. Receipt material mendahului pembayaran. Ledger, stock, state, manfaat dan audit menggunakan transaksi/world lock yang sama. Retry invoice/penyelesaian tidak menghasilkan transfer atau efek ganda.

Kebijakan aktif: `MARKET_FEE_ADJUSTMENT` (75–125 bp) dan `PUBLIC_EMPLOYMENT` (1–20 pekerjaan, upah 30–100 NUS, waktu kerja lima menit). Keduanya memerlukan proposal disetujui + kepala, efektif tick berikutnya, durasi 8–40 tick, cooldown delapan tick. Padat karya memerlukan budget pengembangan ekonomi/escrow nyata; sisa lowongan dikembalikan saat berakhir, upah pekerjaan berjalan tetap ditahan. Pejabat dan pekerja yang masih punya pekerjaan aktif tidak dapat mengambil pekerjaan publik bersamaan. Fee lama tetap tersimpan pada transaksi yang sudah diselesaikan.

## G05 — Pemilu

Pemilu awal hanya Sumberjati. Dua kandidat NPC tersedia agar kontestasi bisa berjalan; warga dapat mendaftar. Aturan immutable `0.4.0-alpha.1`: pendaftaran 5 menit, kampanye 5 menit, voting 5 menit, pengesahan 1 menit; term 90 hari nyata. Minimum level 5, umur akun/domisili alpha 0 hari; target produksi GDD 14 hari belum diaktifkan. Maksimum dua masa jabatan Kades pemain seumur hidup. Incumbent boleh mengikuti kontestasi wilayahnya bila batas masa jabatan belum habis; jabatan major lain menghalangi.

Daftar pemilih dibekukan ketika voting dibuka. Riwayat domisili direkonstruksi pada cutoff yang diumumkan; register world/cycle/actor mencegah hak ganda akibat perpindahan. Pemain baru setelah snapshot tidak disisipkan. Satu ballot per pemilih/pemilihan. Retry pilihan sama mengembalikan receipt sama; pilihan berbeda ditolak. Ballot ada di schema `governance_private`; tidak tersedia untuk role game, tabel frontend, audit publik atau outbox. Hanya receipt sendiri ditampilkan. Hasil dan agregat pilihan baru dibuka setelah sertifikasi, atau keputusan runoff/cancellation setelah voting selesai. SQL role biasa tidak mendapat akses ballot.

N adalah jumlah **ballot pemain sah**, bukan jumlah akun/roster. Bobot pemain = `0,4 × min(1,N/20)`; sisa bobot berasal dari NPC. NPC utility = 30% reputasi + 25% catatan pemerintahan + 25% keselarasan fokus/cohort + 20% kontribusi komunitas; noise kecil dari seed/hash. Pemain baru memakai record netral 50; kekayaan dan bonus incumbent tidak menjadi input. Pembagian integer largest remainder menjaga total setiap cohort. Snapshot dibuat sekali dalam transaksi; waktu proses tertunda memakai state cohort/indikator saat snapshot disimpan.

Skor dibandingkan sebagai bilangan rasional integer. Imbang → satu runoff dengan kandidat terikat; imbang kedua → caretaker lalu siklus berikutnya. Kandidat kosong/tunggal → sekali perpanjangan, lalu caretaker. Sertifikasi, pergantian holder, hash hasil dan audit commit bersama; restart/crash tidak menggandakan term/sertifikat. Pemilihan berikutnya dijadwalkan menjelang akhir term, dapat dilihat melalui pemilih siklus di dashboard.

## G06 — Keberlanjutan

Tidak aktif tiga hari: peringatan; lima hari: kewenangan pemain dibekukan/delegasi rutin ditandai; tujuh hari: term diakhiri dan caretaker mengisi kursi. Tanggal akhir term diperiksa langsung pada setiap aksi, tanpa menunggu worker. Aktivitas kembali menghapus warning/delegation pada term yang belum berakhir. Caretaker dilarang membuat proyek/kebijakan/budget baru; pembayaran dan kewajiban yang sudah diotorisasi tetap berjalan melalui bendahara/pengawas NPC. Caretaker diperbarui per jam sampai pengganti tersedia. Pergantian tidak memindahkan kas ke pejabat dan tidak menghapus aset, proposal, proyek atau kontrak.

## G07 — Indikator, audit dan operasi

GPI = 30% welfare aktual + 25% kinerja proyek + 25% kepatuhan budget + 20% integritas. Alpha memakai proyek netral 50, +5 per proyek selesai (maksimum 100); budget 100 selama invariant terpenuhi; integritas netral 50 sebelum modul temuan terbukti. Trust = 80% lama + 20% GPI, dibatasi perubahan lima poin/tick, tanpa rumor penalty. Kades/lurah aktif mendapat governance record dari hasil aktual. Pengusul mendapat +2 community per proyek terverifikasi, maksimum 100.

Audit append-only memuat event keys/parameters, scope, actor, aggregate dan waktu. Event publik memakai transactional outbox dengan ruleset/world/aggregate version. Aktivitas ballot tidak dipublikasikan. Dashboard menampilkan antrean proposal, office delegation dan proyek. `Diagnostics` in-process menyediakan denied, accepted/duplicate ballots, inactive offices, unresolved proposals, budget failures, completion rate, worker lag. Counter denied/duplicate/failure bersifat per proses; total persisten berasal dari DB. Metrik ballot live tidak diekspos melalui player HTTP. Adapter monitoring operator terautentikasi merupakan pekerjaan deployment.

## API

Semua route governance memerlukan sesi cookie HttpOnly/SameSite yang sama dengan ekonomi. GET ekonomi memigrasikan path cookie v0.3 ke `/v1` dan memberi CSRF token. POST memerlukan Origin localhost/127.0.0.1:3000, Content-Type JSON, X-CSRF-Token, Idempotency-Key, body maksimum 16 KiB, decode field ketat. Semua mutasi mengunci world bersama ledger/market/tick. Bootstrap tidak diulang pada restart.

| Method | Route di bawah `/v1/governance` |
|---|---|
| GET | root snapshot, `regions/{id}`, `regions/{id}/offices`, `/proposals`, `/policies`, `/projects`, `/finance` |
| GET | `proposals/{id}`, `projects/{id}/progress`, `elections`, `elections/{id}`, `/eligibility`, `/results` |
| GET | `characters/me/offices`, `audit-events`, `metrics` (agregat aman untuk pemain) |
| POST | `proposals`, `proposals/{id}/decisions`, `proposals/{id}/comments`, `council/apply` |
| POST | `budgets`, `budgets/{id}/submit`, `projects/{id}/authorize`, `/bids`, `/verify`, `/complete` |
| POST | `contracts/{id}/pay`, `policies/{proposal_id}/enact`, `public-work/{id}/accept` |
| POST | `elections/{id}/candidates`, `elections/{id}/ballots`, `offices/{term_id}/suspend` |

Alias `/votes` mendukung keputusan/ballot yang sama; GET ballot privat ditolak. List dashboard dibatasi 30 proposal/proyek, 12 budget, lima pemilihan, 40 audit; belum ada pagination arsip. Satu snapshot read-only repeatable-read menyusun dashboard konsisten. Status/error/event memakai key bahasa; salinan tampilan ID/EN berada di frontend.

## Batas operasional

Identitas lokal masih identitas pengujian v0.3, bukan anti multi-account. `NUSA_MODE=production` menutup onboarding lokal. Integrasi identity/SSO, recovery, moderation, production DB roles, rate limit terdistribusi, load test 50–100 pemain dan backup/restore tetap prasyarat closed alpha. World lock global dipilih untuk konsistensi alpha empat wilayah; belum benchmark produksi.

Lurah/camat/bendahara/pengawas seeded NPC; workflow pengangkatan pemain, pergantian tahun fiskal otomatis, pembatalan proyek setelah pengadaan, banding dan temuan korupsi belum masuk slice. Kebijakan tidak bebas skrip: dua template di atas. Sanksi tidak bersumber dari rumor. Aplikasi tetap lokal; Go/PostgreSQL tidak diubah menjadi situs statis atau dipublikasikan tanpa infrastruktur backend.
