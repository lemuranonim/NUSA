# Verifikasi Governance Alpha v0.4

Tanggal: 31 Oktober 2026. Workspace Windows `D:\NUSA`; PostgreSQL 18 proyek port 55432; Go portabel 1.27.3; Next.js 16.4.3. Scope dan batas alpha: [GOVERNANCE_V0.4.md](GOVERNANCE_V0.4.md).

## Hasil

| Pemeriksaan | Hasil |
|---|---|
| `npm run typecheck` | Lulus |
| `npm run build` | Lulus, route `/governance` dihasilkan |
| `npm run test:api` | Lulus; test PostgreSQL dilewati bila env test tidak diset |
| `node scripts/go.mjs vet ./...` | Lulus |
| PostgreSQL world | 7 test tingkat atas lulus |
| PostgreSQL economy | 15 test tingkat atas lulus, termasuk replay 120 tick |
| PostgreSQL governance | 13 test tingkat atas lulus, ditambah satu test model murni |
| Browser | Desktop 1280 dan ponsel 390; ID/EN; tidak ada overflow horizontal |
| Restart proses | Snapshot jabatan, budget, statistik kas, proyek dan hasil pemilu identik |

Total **35 test integrasi PostgreSQL tingkat atas**: suite lengkap pada [log](../artifacts/v04-integration-tests.log) mencakup 34; test jalur pencalonan pemain ditambahkan dan dijalankan terpisah setelah itu, lulus. Tidak ada perubahan implementasi setelah suite lengkap tersebut. Database test bernama `nusa_test_*` terisolasi dan dibersihkan; world utama tidak direset.

Build sempat menemui Windows file lock saat Next preview masih berjalan. Preview dihentikan, kemudian build akhir berhasil. Kesalahan sintaks/nama kolom pada draft migration terdeteksi di database terisolasi dan diperbaiki sebelum diterapkan; versi migration yang sudah berhasil diterapkan tidak ditimpa.

## Pemetaan skenario GDD

| Skenario | Bukti uji |
|---|---|
| GOV-001 warga biasa menandatangani proyek | `AuthorityAndSuccession`: forbidden |
| GOV-002 kepala lintas wilayah | `AuthorityAndSuccession`: forbidden |
| GOV-003 satu ballot/pemilih | PK DB + 100 permintaan dengan key berbeda, satu ballot/receipt |
| GOV-004 pindah domisili | Register world/cycle tetap tunggal; snapshot pemilihan desa kedua tidak menambahkan pemilih yang sama |
| GOV-005 100 ballot bersamaan | `HundredConcurrentPrivateBallots` |
| GOV-006 kandidat kosong/tunggal | Perpanjangan sekali lalu caretaker |
| GOV-007 skor seri | Model rational tally + `RunoffAfterExactTie` di PostgreSQL |
| GOV-008 pejabat tidak aktif | Warning/delegation diuji; aktivitas pulih menghapus flag |
| GOV-009 term berakhir | Permission langsung ditolak pada waktu akhir, sebelum worker |
| GOV-010 proyek hampir bersamaan | Dua proyek bersaing untuk sisa pagu satu proyek; tepat satu berhasil |
| GOV-011 pembayaran retry | Journal count tidak bertambah setelah retry invoice |
| GOV-012 bahan belum lengkap | Proyek tanpa pasokan tetap procurement, pelayanan dunia tidak berubah |
| GOV-013 usaha pejabat/pengusul | Penawaran sendiri ditolak; riwayat pemilik tetap menimbulkan konflik setelah transfer |
| GOV-014 crash sertifikasi | Sertifikasi/term di-rollback bersama; pemulihan menghasilkan satu sertifikat |
| GOV-015 pergantian jabatan | Invariant saldo/stock/budget dan dunia tetap utuh; pemain pemenang melepaskan kursi BPD |
| GOV-016 fee melampaui batas | Proposal ditolak; kebijakan sah baru efektif tick berikutnya dan kembali normal saat expiry |
| GOV-017 preferensi NPC deterministik | Urutan kandidat tidak mengubah hasil; cohort votes terkonservasi; dua world terintegrasi replay 12 tick menghasilkan hash sama |
| GOV-018 privasi ballot | Anonymous 401; session sah membaca ballot 403; hasil dini 409; SQL role NOLOGIN tidak dapat SELECT ballot |

Tambahan: pemisahan proposer/reviewer; budget revision membawa komitmen tanpa mint; receipt mendahului pembayaran; konstruksi/inspeksi/settlement memberi manfaat satu kali; public work membayar satu kali dan mengembalikan dana lowongan sisa; kandidat pemain terverifikasi dapat menang, mendapatkan permission kepala, dan berhenti memenuhi syarat setelah dua masa jabatan.

Setiap fixture memeriksa ledger seimbang, saldo cocok dengan ledger, inventory cocok dengan movement, budget tidak melampaui pagu, dan supply tetap 10.000.000 NUS. Suite ekonomi lama juga memeriksa reserved stock, escrow, price-time/FIFO, partial fills, payroll, shipment dan isolasi world.

## Bukti pada world lokal

- ID tetap `93432424-0ecb-586c-85d8-eb0efe22fa50`; epoch tetap `2026-10-30T22:50:25Z`; tick berlanjut ke 1, phase `GOVERNANCE_ALPHA`.
- Profil Arga Pratama dan 21 bisnis dari v0.3 tetap terbaca. Cookie lama berhasil dipromosikan ke path bersama `/v1`.
- Melalui UI, Arga mengusulkan fasilitas pasar dan mengambil kursi BPD pertama. Proposal sendiri tidak menyediakan kontrol self-review. Dua reviewer NPC menyetujui; ledger mencadangkan 40.000 NUS; vendor nyata memasok material dan menerima pembayaran.
- Proyek pasar sedang **konstruksi satu jam waktu nyata** saat verifikasi selesai; tidak dipercepat agar tampak selesai. Penyelesaian lengkap diverifikasi pada test terisolasi.
- Pemilu Sumberjati pertama disahkan setelah startup/catch-up: NPC 1 50,76%, NPC 2 49,24%; tidak ada ballot pemain pada world utama. Kepala baru menjabat sampai 29 Januari 2027; jadwal siklus berikutnya tersimpan. Selector siklus menampilkan hasil lama dan kontestasi mendatang.
- Inspeksi akhir: supply 10.000.000 NUS, 0 journal tidak seimbang, 0 mismatch saldo, 0 mismatch inventory, 0 outbox tertunda; belanja publik 2.525 NUS, komitmen 38.725 NUS. Ini mencakup kewajiban proyek v0.3 yang berhasil diselesaikan melalui callback governance.
- Kas Sumberjati 458.880 NUS; pagu infrastruktur 200.000, realisasi 2.525, komitmen 38.725, sisa izin 158.750. Kas, escrow dan pagu tidak disamakan.

[Inspeksi publik final](../artifacts/v04-public-inspection.json) · [Sebelum restart](../artifacts/governance-before-restart.json) · [Sesudah restart](../artifacts/governance-after-restart.json). Snapshot render sebelum/sesudah restart identik; timer konstruksi sengaja tidak menjadi bagian pembandingan.

## Pemeriksaan tampilan

Dashboard ID/EN menghubungkan region, jabatan dan masa tugas, kandidat/jadwal/hasil, kursi BPD, proposal/komentar, otorisasi sesuai izin, budget revisions, pengadaan/material, kebijakan/padat karya dan audit. Angka tetap berasal dari API. Puspasari menampilkan lurah tanpa kontestasi pemilihan; warga lintas wilayah tidak mendapat form usulan lokal. Navigasi ikon ponsel mempunyai nama aksesibel. Koneksi gagal menahan mutasi dan mempertahankan snapshot terakhir; sesi tidak sah menghapus read model lama.

![Desktop](../artifacts/nusa-v04-desktop.jpg)

[Ponsel](../artifacts/nusa-v04-mobile.jpg) · [Desktop Inggris](../artifacts/nusa-v04-desktop-en.jpg).

Preview dan cluster PostgreSQL proyek dihentikan setelah pemeriksaan. Untuk menjalankan kembali: `npm run dev`, lalu buka `http://127.0.0.1:3000/governance`. Data tersimpan di cluster proyek. Tidak ada deployment publik dalam slice ini.
