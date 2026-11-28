# Dari slice ke closed alpha

Arsitektur aktif: [NUSA v0.6](MASTER_ARCHITECTURE_V0.6.md), di atas [integrasi v0.5.1](UNIFIED_PLAY.md) dan [kerja berulang v0.5.2](WORK_ENERGY.md). [Verifikasi v0.6](VERIFICATION_V0.6.md).

Pembahasan terbaru dari chat Info Game Torn, Developer Magic Wires dan Buat Sites Project NUSA dihimpun dalam [acuan blueprint gabungan](BLUEPRINT_KONSOLIDASI.md). [Agriculture Core v0.8](AGRICULTURE_V0.8.md) aktif di staging sejak 9 November 2026: sewa, benih, tanam, panen, XP, inventory dan perdagangan memakai dunia yang sama. Pengujian lokal, alur API hosted dan tombol UI Indonesia/Inggris lulus. [Bukti rilis](STAGING_AGRICULTURE_REVIEW_V0.8.md). Backup privat lokal sesudah uji juga berhasil direstore, termasuk empat tabel pertanian, setelah persetujuan eksplisit pemilik. Backup Auth/off-device dan pemulihan permission cloud tetap merupakan gate tersendiri.

Acuan aktif: **GDD v0.6 — Master Game Architecture**. Fitur sosial v0.5, governance v0.4, ekonomi v0.3 dan World Foundation v0.2 tetap berjalan pada dunia yang sama. Core Actor, Character, Residency, transaksi/idempotency, event envelope, API dan pemisahan worker kini mempunyai lapisan arsitektur bersama. Blueprint v0.7 dalam tautan yang sama tidak diterapkan sebagai proyek baru atau reset.

## Berikutnya

- [x] Kesinambungan v0.5.1: satu beranda/navigasi/identitas, aktivitas harian persisten, energi/XP/keahlian lintas modul, pengaitan pengalaman demo dan penghentian backend kedua.

- [x] Governance v0.4 alpha: scoped authority, office/terms, musyawarah, election dan prosedur persetujuan/pembayaran.
- [x] Social v0.5 alpha: RT/RW, relasi/block, ruang privat, organisasi/mandat, kegiatan/bukti kontribusi, reputasi dan indikator.
- [x] v0.6 lokal: actor kanonis, karakter/account binding, JWT verifier, API envelope, Core events, durable queue/lease, localized routes dan akun.
- [x] Source deployment/roles, backup lokal dan restore rehearsal, publisher invalidasi privat opsional, OpenAPI dan CI.
- [x] Koneksi Supabase Auth nyata dan sesi pemain terhubung: pemilik berhasil masuk, browser menampilkan Arga Pratama dengan progres yang sama.
- [x] Penguatan lokal: UI recovery/konfirmasi ulang, pengaitan/revokasi sesi, panel operasi dengan grant terpisah, gate Realtime sebelum provider siap, alur lintas domain tanpa edit SQL state dan burst 100 pemain. [60 test PostgreSQL + 12 test frontend](LOCAL_HARDENING_V0.6.md).
- [x] Staging Vercel/Cloud Run/Supabase: Docker build cloud nyata, API privat, WIF khusus proyek/production, secret/runtime SQL roles dan smoke hosted lulus.
- [x] Pemilik mengonfirmasi login akun lama dan pembuatan karakter baru pada staging melalui HP; ini belum merupakan E2E-001 lengkap atau verifikasi lintas gawai oleh agen.
- [x] Cloud Scheduler/worker IAM-private setiap menit untuk tick, deadline aktivitas dan outbox; tiga invokasi otomatis 200, tick 2, job tertinggal selesai dan audit nol selisih. [Bukti](../artifacts/v06-scheduler-cloud-execution.json).
- [ ] E2E-001 lengkap pada stack hosted, termasuk pekerjaan, pasar, koperasi, pengadaan dan perubahan infrastruktur.
- [ ] Verifikasi pengiriman email/recovery nyata, private Broadcast policy, operator provisioning dan anti multi-account lanjutan.
- [ ] External error/lag alerts, monitoring biaya yang disetujui, backup/restore hosted dan benchmark/soak pemain. Kontrol biaya masih ditunda sesuai keputusan pemilik.
- [ ] Supabase private Broadcast, penyedia terjemahan otomatis, provisioning moderator, banding/sanksi reputasi, dan lifecycle pembubaran organisasi.
- [ ] Balancing jangka panjang, konsumsi/spoilage tambahan, welfare/events lengkap.

## Urutan World Module v0.2

- [x] World Foundation P0, termasuk clock dan commit tick dasar.
- [ ] Reliability lanjutan: feed lokal sudah ada; remote broadcast, snapshot periodik, backup/restore dan operasi produksi masih diperlukan.
- [x] Population & Production alpha: upah, konsumsi FOOD, kapasitas, reservasi input dan production jobs.
- [x] Markets & Logistics alpha: ledger relasional, harga referensi, order dan shipment.
- [ ] Events & Welfare lengkap: modifier internal, coverage dan welfare sudah ada; kalender event lengkap belum.
- [ ] Simulation Admin produksi: inspector/replay/skenario ekonomi teruji; operator UI dan benchmark beban belum.

Checklist historis di bawah mencatat **demo v0.1**, bukan fitur v0.2 yang otomatis dianggap selesai.

## Selesai pada slice ini

- [x] Repo Next.js + Go, view server-authoritative dan dua bahasa.
- [x] Empat wilayah awal dengan hierarki penuh, karakter persisten lokal.
- [x] Pekerjaan, panen, pelatihan, kontribusi sosial, inventory dan pasar dengan escrow.
- [x] Ledger uang, pajak ke kas, replay protection dan tick persisten.
- [x] Feed, koperasi, proposal, dewan NPC dan satu pemilihan prototipe per desa.
- [x] Adapter PostgreSQL dan jalur exchange identitas Supabase.

## Foundation untuk pemain sungguhan

- [ ] Hubungkan Supabase/PostgreSQL nyata, test migration/rollback dan backup/restore.
- [ ] Normalisasi `profiles`, `characters`, `regions`, `wallets`, `ledger_entries`, `inventories`, `market_orders`, `simulation_ticks` dan entitas governance. Pertahankan transaksi dan replay protection.
- [ ] Session revocation, account recovery, role admin, moderation, audit publik anggaran dan rate limit terdistribusi.
- [ ] Seed/version migration untuk konten; jangan reset dunia setiap deployment.
- [ ] Container/deployment Go dan Next, TLS, health/readiness, log terstruktur dan error monitoring.

## Life & economy

- [ ] Pekerjaan tertunda, kontrak kerja, lahan, bisnis dan resep produksi.
- [ ] Kurva skill/XP, biaya operasi dan sumber/sink yang diseimbangkan lewat simulasi.
- [ ] Logistik antardesa, konsumsi NPC terhadap penawaran pemain, batas konsentrasi aset.

## Living world

- [ ] Population cohorts, konsumsi pangan, kesejahteraan, pengangguran dan migrasi.
- [ ] Event alam/ekonomi, produksi berdasarkan cuaca+infrastruktur dan riwayat indikator.
- [ ] Dashboard balancing dan pengujian replay deterministik lintas versi engine.

## Community & governance

- [x] Organisasi buatan pemain, kewenangan jabatan terpisah dan konflik kepentingan pada alpha v0.5.
- [x] Musyawarah alpha dengan tahap kelayakan, persetujuan, material, kontraktor dan audit.
- [x] Kalender pemilihan berulang, masa jabatan, delegasi dan fallback pejabat tidak aktif pada governance alpha.
- [x] Report/block, queue peninjauan sesuai scope dan audit moderasi alpha.
- [ ] Anti multi-account produksi, provisioning operator, banding dan sanksi lintas komunitas.

## Closed alpha 50–100 pemain

- [ ] Playtest, load test, analisis konsentrasi kekayaan, inflasi dan retensi D1/D7.
- [ ] Observability worker/tick, uji pemulihan crash dan concurrency terhadap PostgreSQL nyata.
- [ ] Realtime, tutorial progresif, PWA offline shell dan aksesibilitas menyeluruh.
- [ ] Nilai ulang scope sebelum Flutter, pemilihan provinsi, industri kompleks atau monetisasi.

Kriteria slice selesai bukan kriteria closed alpha. Fitur parsial di atas sengaja ditandai sesuai keadaan implementasinya.

Pemetaan terkini terhadap milestone dan exit criteria blueprint: [Status GDD v0.6](GDD_V0.6_STATUS.md).
