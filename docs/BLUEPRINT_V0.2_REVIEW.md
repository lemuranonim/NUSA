# Review blueprint v0.2 terhadap prototipe v0.1

Diperiksa 31 Oktober 2026, Asia/Bangkok.

Sumber terbaru: **[Info Game Torn — tautan v0.2 lengkap](https://chatgpt.com/share/6ae4dae3-75b4-83ec-b5aa-72bc96700b6e?ogimg=plain)**, respons berjudul **Project NUSA — Game Design Document (GDD) v0.2 — World Design & Simulation (Technical Design Specification)**. Pesan pengguna meminta kelanjutan World Design & Simulation yang konsisten dengan blueprint v0.1.

**Seluruh bagian 1–16, brief P0, Definition of Done dan kesimpulan sudah dibaca** melalui tautan baru. Batas 20.000 karakter pada pembaca chat asal tidak lagi menghalangi review. Ekstraksi teks halaman disimpan di [referensi lengkap](sources/nusa-gdd-v0.2.rendered.txt); tabel dan formula mengikuti tata letak teks DOM. Dokumen review ini bukan klaim implementasi v0.2.

Temuan terpenting dari bagian akhir: **World Foundation P0 menjadi prioritas sebelum perluasan ekonomi dan governance**. GDD secara eksplisit melarang penyimpanan seluruh state kritis dalam satu kolom JSONB. **P0 kini diimplementasikan dengan repository PostgreSQL relasional terpisah**; aggregate lama hanya melayani demo v0.1 di `/demo`. Lihat [verifikasi implementasi](VERIFICATION_P0.md).

## Perubahan yang terkonfirmasi

| Area | Ketentuan v0.2 yang terbaca | Kondisi demo v0.1 saat review awal |
|---|---|---|
| World seed | Provinsi Samudra → Kabupaten Arunika → Kecamatan Cendana/Mandala → Sumberjati, Tirtaasri, Mekarjaya, Puspasari. Populasi NPC 2.500 / 1.800 / 2.100 / 3.700, total 10.100; pemain dihitung terpisah. | Seed lama: Provinsi Arunika, Kabupaten Tirta Kencana; Wonorejo, Karangwangi dan Bandarharja masih dipakai. |
| Kalender | 1 hari dunia = 6 jam nyata; kalender dihitung dari `world_epoch_at`; real time dan world time dipisahkan. | Default demo 60 detik/hari, indeks berdasarkan Unix epoch, belum epoch dan ruleset tersimpan per dunia. |
| Sumber daya | Tanah, air, lahan dan kapasitas industri menjadi input atau pembatas; parameter berasal dari seed. | Panen langsung memberi beras berdasarkan energi, infrastruktur dan skill; belum reservasi lahan/air/input. |
| Populasi | Cohort berisi headcount, usia kerja, jumlah bekerja, skill, pendapatan dan profil konsumsi. Kebutuhan dipisahkan dari permintaan yang mampu dibeli. | Populasi baru satu angka per wilayah; belum cohort, pendapatan rumah tangga atau konsumsi aktual. |
| Komoditas | `GRAIN`, `VEGETABLE`, `LUMBER`, `FOOD`, `TOOLS`; resep mengonsumsi input dan membayar tenaga kerja. | Item prototipe `rice`, `wood`, `fish`; belum rantai resep dan pekerjaan produksi tertunda. |
| Pasar NPC | Pembelian didukung saldo nyata, penjualan didukung stok nyata. Harga referensi terpisah dari harga order; contoh stabilisasi ±10% per tick. | NPC punya wallet terbatas, tetapi stok bertambah lewat rumus sederhana dan saldo ditambah faucet otomatis; belum market matching berbasis permintaan mampu beli. |
| Konektivitas | Region graph, atribut rute, biaya/waktu/kapasitas, reservasi barang dan dana, shipment `in_transit`, kedatangan tertunda. | Pasar masih lokal; belum route graph atau shipment. |
| Kesejahteraan | Food coverage, employment, infrastructure, public services, trust dan welfare; contoh bobot welfare 35/25/20/20. Trust terpisah dari welfare. | Indikator saat ini infrastructure, happiness dan weather. |
| Pembangunan | Butuh material, tenaga kerja dan dana. Efek baru berlaku setelah seluruh kebutuhan terpenuhi dan selesai; modifier/histori menyimpan jejak. | Hanya anggaran dan durasi 3 tick, efek umum +8 infrastruktur/+5 happiness; belum material dan modifier terstruktur. |
| Engine | Action Processor dan World Tick Processor; PostgreSQL otoritatif; pipeline berurutan, hasil deterministik, `ruleset_version`, seed, input state version dan transactional outbox. | Endpoint aksi dan worker sudah terpisah secara fungsi tetapi satu proses. File store masih default lokal; adapter PostgreSQL masih aggregate JSONB; belum ruleset/version/outbox atau pure simulation calculation. |
| Transaksi dan recovery | Row/advisory lock, constraint unik `(world_id, tick_no)`, retry concurrency terkontrol, exactly-once state effect dan outbox setelah commit. `SKIP LOCKED` untuk antrean, bukan melewati data ekonomi saat tick. | Lock aggregate dan receipt sudah ada; belum tick ledger relasional, retry serialization failure dan outbox. |
| Dynamic events | Rule berversi dengan prasyarat, probabilitas deterministik, masa berlaku, modifier dan recovery; dampak tidak diterapkan dua kali. | Cuaca periodik dan feed sederhana; belum event lifecycle atau modifier. |
| Database | Tabel domain pada satu PostgreSQL: worlds, regions, region_states, population_cohorts, region_resources, region_stocks, region_prices, simulation_ticks dan perluasan routes/actions/history/outbox. Saldo, stok, status dan relasi memakai kolom relasional. | Migration saat ini hanya `public.nusa_world_state` dengan JSONB aggregate. Belum sesuai ketentuan penyimpanan kritis v0.2. |
| API | Read API `/v1/worlds/current`, `/v1/regions` beserta overview/resources/market/history/routes; command domain terpisah. Produksi mereservasi input dan mengembalikan `202 Accepted` dengan scheduled action idempotent. | `/api/world` dan `/api/actions` masih endpoint aggregate dengan hasil aktivitas instan. |
| Ruleset | Konfigurasi berversi, tick baseline 21.600 detik, contoh catch-up maksimum 4 per run, snapshot interval 20 tick; versi lama tidak diedit diam-diam. Nilai contoh perlu balancing. | Parameter masih tersebar di kode, catch-up maksimal 96; belum ruleset immutable atau snapshot/replay berversi. |
| Observability | Durasi/lag/kegagalan tick, pending actions/outbox, invariant failure, food coverage dan money supply; snapshot berbeda fungsi dari backup/PITR. | Log dasar dan ringkasan ekonomi; belum metrik operasional, snapshot atau recovery PostgreSQL yang diuji. |
| Acceptance criteria | S01 120 idle ticks; S02 shock pertanian −30%; S03 dampak jalan pada logistik; S04 100 transaksi simultan; S05 crash sebelum/sesudah commit; S06 replay dengan hash setiap tick identik. | 11 tes prototipe mencakup sebagian transaksi dan restart file; belum membuktikan enam skenario v0.2. |

## Dampak dan urutan yang disarankan

Berikut penilaian implementasi dari perbandingan kode, bukan tambahan ketentuan GDD:

1. Kerjakan [World Foundation P0](WORLD_FOUNDATION_P0.md): migration relasional, seed, hierarki, state awal, read API, clock, engine murni, commit tick, log/metrik dan test.
2. Tetapkan strategi transisi dari prototipe: gunakan world identity/seed berversi dan migrasi eksplisit; jangan mereset state atau memetakan ulang karakter secara diam-diam.
3. Bangun scheduler, retry/recovery, tick history dan pengujian replay. Tambahkan outbox saat mulai menerbitkan event lintas proses.
4. Lanjutkan cohort, produksi dan konsumsi; sesudahnya pasar/logistik, event/welfare, lalu admin/scenario tests sesuai urutan backlog GDD.
5. Perluas ekonomi pemain dan governance setelah fondasi dunia konsisten. Fitur voting yang sudah ada tetap diperlakukan sebagai demo v0.1, bukan pemenuhan scope P0 baru.

Tabel ini mempertahankan perbandingan historis dengan demo v0.1. Status implementasi terbaru ada pada [World Foundation P0](WORLD_FOUNDATION_P0.md): fondasi baru memakai dunia/database relasional sendiri, sedangkan karakter dan data demo tetap disimpan terpisah.
