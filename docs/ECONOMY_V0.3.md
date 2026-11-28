# Economic Alpha v0.3 — keputusan implementasi

Acuan: GDD Economic System Design v0.3, 19 bagian, pada [tautan Share yang dikirim pengguna](https://chatgpt.com/share/6ae586c9-646c-83ec-8ee8-e1aa1651fc0b). [Salinan terverifikasi](sources/nusa-gdd-v0.3.share-verified.txt) cocok dengan isi ekonomi pada chat sumber setelah normalisasi whitespace. Rumus/tabel mengikuti teks render halaman. Tautan juga memuat v0.4; pemerintahan pemain tetap modul berikutnya, sesuai scope v0.3.

## E01–E02: uang, barang, audit

- Satu NUS = satu integer minor unit. Settlement tidak memakai floating point.
- Supply awal 10.000.000: household 4.000.000, produsen NPC 2.900.000 + logistik 100.000, alokasi publik 2.000.000, reserve 1.000.000. Control account negatif dikecualikan dari supply; escrow tetap dihitung.
- Starter 2.000 dipindahkan dari reserve, maksimal 100 profil lokal. Pendaftaran usaha memindahkan 1.000 modal dan 100 fee publik. Akun pribadi/usaha terpisah.
- Jurnal minimal dua entri dan total nol. Database menolak jurnal kosong/tidak seimbang, perubahan histori, penambahan entri ke jurnal dari transaksi lama, dan perubahan balance langsung. Trigger entri memperbarui balance dalam transaksi yang sama.
- Lima komoditas: GRAIN, VEGETABLE, LUMBER, FOOD, TOOLS. WATER/FOREST adalah sumber daya wilayah.
- Inventory per owner/location/bucket, dengan quantity dan cost value. Hanya movement yang mengubah balance. Reservation menghubungkan reserved stock ke order/job. Consumed/spoiled adalah pengurangan, bukan bucket aktif.
- WAC memakai biaya historis integer: pengambilan sebagian memakai floor, pengambilan seluruh quantity mengambil seluruh sisa cost value. Harga beli menjadi nilai stok pembeli; upah produksi/freight dikapitalisasi pada barang hasilnya.
- Bootstrap per wilayah: produsen GRAIN 1.000, VEGETABLE 400, LUMBER 300, FOOD 600, TOOLS 100; pengolah FOOD menerima 600 GRAIN dan pembuat TOOLS 600 LUMBER sebagai input awal. Semua movement bertipe BOOTSTRAP. Kuantitas/valuasi awal merupakan asumsi alpha.

## E03: pekerjaan dan produksi

| Resep | Input/batch | Potensi output | Waktu nyata | Upah/batch |
|---|---|---:|---:|---:|
| GRAIN | 2 WATER + lahan + labor | 5 | 20 menit | 5 NUS |
| VEGETABLE | 2 WATER + lahan + labor | 4 | 20 menit | 5 NUS |
| LUMBER | 2 FOREST + labor | 3 | 25 menit | 5 NUS |
| FOOD | 3 GRAIN + labor + industri | 2 | 15 menit | 5 NUS |
| TOOLS | 2 LUMBER + labor + industri | 1 | 30 menit | 5 NUS |

Resep LUMBER, upah dan kapasitas adalah balancing alpha. Faktor pertanian: tanah/cuaca `0,5 + score × 0,005`, infrastruktur `0,75 + score × 0,0025`. Nonpertanian memakai faktor infrastruktur. Engine menghitung integer fixed-point dengan floor berurutan. Output difinalkan saat job dimulai; input/labor/cash/capacity adalah batas nyata.

Usaha pemain mempunyai kapasitas 10, maksimal tiga usaha per profil. Labor sementara berasal dari working-age yang belum employed pada cohort, dikurangi job/proyek berjalan. NPC menggunakan alokasi employed per sektor. Posisi daily work pemain mengurangi slot NPC agar tidak dihitung dua kali.

Bahan direservasi dan upah di-escrow. Air/hutan dikonsumsi saat mulai. Cancel sebelum jatuh tempo mengembalikan bahan/upah; air/hutan yang terpakai tidak kembali. Completion mengonsumsi input reserved, membuat output, membayar rumah tangga dan mencatat event dalam satu commit. Job selesai/cancelled tidak menghasilkan output lagi.

Aturan awal v0.3 membatasi daily work: 50 NUS, lima menit nyata, sekali per rolling 24 jam dan satu kontrak aktif. **Sejak v0.5.2**, kontrak dapat diulang setelah selesai dengan biaya 25 energi; pemulihan energi dijeda selama bekerja. Pemberi kerja tetap menyediakan seluruh upah di awal. Energi, XP dan keahlian kini memakai profil terpadu. Lihat [aturan aktif](WORK_ENERGY.md).

## E04–E05: pasar dan siklus NPC

Limit buy/sell dan IOC. Price-time priority menggunakan sequence stabil; resting order menentukan harga. Partial fill/cancel mengembalikan hanya sisanya. Batas harga 1.000.000 NUS/unit dan quantity 100.000 menjaga perkalian nilai transaksi. Self trade dan aktor dengan beneficial owner yang sama dilewati.

Buy escrow menahan limit × quantity; selisih harga dikembalikan saat fill. Sell order mereservasi barang. Fee 100 basis points dibulatkan half-up dari gross, dipotong dari hasil penjual, dan masuk treasury wilayah pasar. Tidak ada market order tanpa price limit. Ledger, movement, order, trade dan outbox diselesaikan atomik.

Book dibatasi 1.000 order aktif per world/region/commodity, sesuai batas scan matching. Perintah yang meninggalkan book melebihi kapasitas digulung balik; order yang mengurangi book penuh tetap dapat diproses. Ini mencegah crossed order tertinggal di luar batas pemrosesan.

Setiap enam jam, empat wilayah menjalankan produksi/upah, offer, pembelian input/pangan, konsumsi, dan welfare. Ada lima produsen NPC per wilayah serta satu household aggregate. Produsen mempertahankan cash reserve 5.000, target stok tiga world days, maksimum 12 batch, dan offer maksimum 80% available stock. Tidak ada uang/hasil otomatis ketika kas/bahan kurang. Kas di bawah upah menandai insolvent dan dapat pulih setelah mendapat kas.

Kebutuhan FOOD adalah `ceil(populasi/100)` unit per world day, total 101. Pembelian dibatasi kas. Food coverage memakai konsumsi aktual; welfare = 80% nilai sebelumnya + 20% coverage. Jika pasokan lokal kurang, household dapat membeli di pasar lain dan membayar shipment. Transit tidak dihitung sebagai pangan tersedia. VEGETABLE dapat diproduksi/diperdagangkan; konsumsi sekunder dan spoilage belum aktif.

Offer NPC bereaksi terhadap stock/cost dengan perubahan per tick terbatas; transaksi mengikuti order yang bertemu. VWAP per wilayah/komoditas disimpan setiap tick. Tanpa trade, referensi sebelumnya/base dipertahankan dengan `stale=true`, tidak dijadikan nol. CPI berbobot tetap sama untuk FOOD/VEGETABLE pada empat wilayah. Parameter ini perlu balancing lanjutan sebelum pemain publik.

## E06: shipment, budget, proyek

Graph mempunyai 12 rute langsung. Asumsi awal: jarak 15–35 unit simulasi, satu menit per unit jarak, biaya dasar 5, tarif 1, condition 60. Biaya `base + ceil(distance × quantity × rate × road_factor_bp / 10000)`, dengan `road_factor_bp = 15000 − condition × 100`.

Pembelian menyelesaikan ownership di wilayah asal. Shipment memindahkan available ke transit; freight dibayar ke logistik. Tujuan menerima barang sekali setelah `arrives_at`, termasuk kapitalisasi freight. Route version, road factor, biaya dan ETA tersimpan; jalan baru tidak mengubah kontrak berjalan. Endpoint rute immutable.

Budget memiliki allocated/committed/spent; cash bebas terpisah dari escrow. Puspasari memakai alokasi belanja publik alpha, bukan implementasi pemerintahan desa yang identik dengan tiga desa lainnya.

ROAD_UPGRADE memakai caretaker NPC: warga mengusulkan rute asal domisilinya, maksimal satu proyek per wilayah per 24 jam nyata, condition di bawah 90. Backend memeriksa budget/cash/labor dan penawaran perusahaan milik proposer. Komitmen maksimal 20.000 di-escrow. Pengadaan membeli 20 LUMBER dan 10 TOOLS lewat pasar dengan price limit 100/200; kegagalan menggulung balik seluruh transaksi.

Material dikonsumsi ketika konstruksi dimulai. Konstruksi satu jam, 80 labor units, upah 400. Completion membayar upah, mengembalikan sisa escrow, memindahkan commitment ke spent aktual, menaikkan condition rute 10 (maksimal 90) dan infrastruktur wilayah 2. Approval politik, tender berjenjang, ownership history dan kewenangan bendahara mengikuti v0.4. Pemain tidak dapat memilih rekening pencairan treasury.

## E07: operasi, indikator, replay

Semua writer mengunci world terlebih dahulu. World/economic tick memakai satu transaksi serializable dengan retry; command/job memakai transaksi dengan lock world yang sama. Ini mendahulukan correctness pada empat wilayah. Optimisasi lock dan snapshot commit perlu benchmark.

Pure production planner tidak membaca DB/waktu/random global. Orkestrator mengambil data terurut dan mem-posting lewat service yang sama dengan pemain. Hash ekonomi mencakup saldo, inventory, order, jobs, routes, effects, budgets, projects, indikator dan price history secara kanonis. Commit time/publish acknowledgment/database tes dikecualikan. Due dates aksi nyata tetap termasuk sebagai input gameplay; replay command memerlukan request key/waktu yang sama.

Hash World Foundation hanya mencakup world/environment, sedangkan economic tick memiliki hash terpisah. `world.region_stocks` dipertahankan sebagai seed P0 lama, bukan sumber inventory v0.3. Sumber otoritatif barang adalah `economy.inventory_balances` plus movements/reservations.

Outbox world/ekonomi dikirim ke feed database lokal dengan event ID unik dan acknowledgment atomik. Publish ulang tidak menduplikasi feed. Remote broadcast/Supabase Realtime belum dikonfigurasi. Inspector mencakup supply, audit mismatch, NPC liquidity, employment basis, konsentrasi saldo, public commitments/spending dan trade velocity empat tick. Metrik: `/metrics` (world), `/v1/economy/metrics` (economy). Modifier produksi serta mint/burn hanya API Go internal beralasan dan diaudit.

## Kontrak HTTP

Mutasi memerlukan sesi, Origin lokal, JSON, CSRF dan idempotency. Endpoint GDD tersedia bersama API agregat dashboard.

| Method | Path |
|---|---|
| GET | `/v1/economy`, `/v1/economy/wallet`, `/v1/economy/transactions`, `/v1/economy/inventory`, `/v1/economy/jobs`, `/v1/economy/recipes` |
| POST | `/v1/economy/session` lokal, `/v1/economy/transfers`, `/v1/economy/businesses`, `/v1/economy/production-jobs`, `/v1/economy/shipments`, `/v1/economy/public-projects` |
| POST | `/v1/economy/jobs/{id}/accept` |
| GET | `/v1/economy/production-jobs/{id}`, `/v1/economy/shipments/{id}`, `/v1/economy/businesses/{id}`, `/v1/economy/businesses/{id}/financials` |
| GET | `/v1/markets/{regionId}/orderbook`, `/v1/markets/{regionId}/prices` |
| POST | `/v1/markets/{regionId}/orders` |
| GET / DELETE | `/v1/markets/orders/{id}` |
| GET | `/v1/economy/inspector`, `/v1/economy/metrics` |

Alias dashboard: `/v1/economy/orders`, `/production`, `/work`, `/capital`, `/cancel` di bawah `/v1/economy`, serta POST `/v1/economy/orders/{id}/cancel`. Payload pasar kontrak menggunakan `commodity_code`/`limit_price_minor`; alias menggunakan `commodity`/`price_minor`. Respons order memakai `id`, `remaining`, `price_minor`, `status`; partial berarti open dengan remaining lebih kecil dari quantity.

## Sebelum closed alpha publik

Character/Supabase Auth, recovery/anti multi-account, production roles/deployment/TLS, backup/restore, load test lintas proses, balancing jangka panjang, konsumsi/spoilage tambahan, operator berotorisasi dan governance v0.4 masih diperlukan. Save demo lama tetap terpisah. Lihat [verifikasi](VERIFICATION_V0.3.md) dan [roadmap](ROADMAP.md).
