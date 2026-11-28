# World Foundation P0 — acuan GDD v0.2

Sumber: [Project NUSA GDD v0.2](https://chatgpt.com/share/6ae4dae3-75b4-83ec-b5aa-72bc96700b6e?ogimg=plain), bagian 15, dibaca lengkap 31 Oktober 2026. **World Foundation P0 sudah diimplementasikan**, dengan bukti pada [verifikasi P0](VERIFICATION_P0.md). Cakupan ini belum mencakup seluruh World Module atau closed alpha.

## Objective

Bangun satu dunia persisten dengan hierarki administratif fiktif, state wilayah terstruktur, populasi NPC agregat, sumber daya dasar, dan clock yang dapat diuji secara deterministik. Stack: Go, PostgreSQL/Supabase, Next.js.

## Scope wajib

- [x] Migration relasional `worlds`, `regions`, `region_states`, `population_cohorts`, `region_resources`, `simulation_ticks`.
- [x] Seed berversi: Provinsi Samudra; Kabupaten Arunika; Kecamatan Cendana dan Mandala; Desa Sumberjati, Tirtaasri, Mekarjaya, Kelurahan Puspasari.
- [x] Validasi tipe parent/child, parent dalam world yang sama, serta hierarki tanpa siklus.
- [x] API pembacaan World dan Region; Next.js menampilkan hierarki dan kondisi awal empat wilayah.
- [x] Calculation engine tanpa side effect HTTP, database, waktu global, atau randomness global.
- [x] World epoch, seed, ruleset dan clock tersimpan; baseline 1 tick per 6 jam nyata (21.600 detik).
- [x] Commit delta state dan record tick atomik; constraint unik `(world_id, tick_no)` dan koordinasi worker mencegah efek ganda.
- [x] Log, metrik dasar dan unit test.
- [x] Seed dan ruleset memiliki versi; riwayat ruleset yang sudah dipakai tidak ditimpa.

## Parameter seed yang terbaca

| Wilayah | Kecamatan | NPC | Tanah | Air | Infrastruktur | Kapasitas lahan | Kapasitas industri |
|---|---|---:|---:|---:|---:|---:|---:|
| Sumberjati | Cendana | 2.500 | 90 | 70 | 45 | 1.000 | 100 |
| Tirtaasri | Cendana | 1.800 | 75 | 95 | 40 | 750 | 100 |
| Mekarjaya | Mandala | 2.100 | 55 | 65 | 70 | 250 | 650 |
| Puspasari | Mandala | 3.700 | 35 | 60 | 85 | 100 | 250 |

Total NPC 10.100, terpisah dari karakter pemain. Contoh cohort Sumberjati: pertanian 900; perdagangan/jasa 450; industri/pekerja 350; belum/tidak bekerja 800. Nilai usia kerja, employed count, pendapatan dan distribusi cohort wilayah lain belum lengkap dalam GDD; asumsi seed lanjutan harus ditandai sebagai keputusan balancing.

## Definition of Done dari brief

1. Next.js menampilkan hierarki dan status awal setiap desa/kelurahan.
2. Go menjalankan tick terjadwal.
3. Tick yang sama tidak menghasilkan perubahan state dua kali.
4. Seed, ruleset dan urutan aksi identik menghasilkan state yang dapat diulang.
5. Invariant populasi dan stok terpenuhi.
6. Restart worker tidak merusak world state.
7. Database siap diperluas untuk Economy dan Governance.

## Skenario penerimaan World Module

Skenario berikut mencakup **World Module lengkap**, sehingga sebagian baru relevan setelah produksi, pasar dan logistik ditambahkan; jangan mengklaim seluruhnya lulus hanya dari tes P0.

| ID | Skenario wajib |
|---|---|
| S01 | 120 tick tanpa pemain; state, stok, harga, saldo dan populasi valid. |
| S02 | Produksi pertanian turun 30%; stok, harga, konsumsi dan pasokan antarwilayah bereaksi sesuai aturan. |
| S03 | Jalan selesai; biaya logistik berubah, shipment berjalan tidak diubah retroaktif tanpa aturan eksplisit. |
| S04 | 100 permintaan transaksi simultan pada stok terbatas; tidak ada saldo/stok negatif atau duplikasi item. |
| S05 | Crash sebelum dan sesudah commit; eksekusi ulang tidak menggandakan efek state. |
| S06 | Dua dunia identik menghasilkan hash identik setiap tick; metadata non-deterministik dikeluarkan dari hash. |

Invariant: stok/saldo tidak negatif; transfer ledger seimbang; jumlah cohort sama dengan total NPC; employed ≤ working age ≤ headcount; tidak ada tick/reward/shipment delivered ganda; komoditas hanya tercipta melalui sumber sah; wilayah selalu berada dalam hierarki world valid.

## Batas scope dan transisi dari prototipe

Pemilihan/politik penuh, saham/perbankan, NPC individual, peta geospasial detail, mobile native dan pembayaran nyata berada di luar P0. Backlog berikutnya mengikuti urutan GDD: Clock & Tick → Population & Production → Markets & Logistics → Events & Welfare → Admin & Tests.

Rekomendasi implementasi: pertahankan demo v0.1 sebagai baseline selama fondasi baru dibangun. Adapter JSONB aggregate bukan target storage v0.2. Penggantian dunia, ID wilayah, mata uang/item dan durasi tick harus memakai rencana migrasi atau world baru yang eksplisit, bukan perubahan diam-diam pada save yang sudah ada.
