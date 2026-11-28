# E2E-001 pada staging hosted

Status 2 November 2026: **alur inti hosted selesai, belum lulus seluruh acceptance**. Akun/karakter, upah/replay, GRAIN/perdagangan, koperasi/mandat, procurement, completion, manfaat dunia, replay mandat dan histori/dashboard terverifikasi. Construction selesai otomatis 23:08:03 WIB dengan deadline asli; infrastructure45→46/public services55→60. Input inventory GRAIN yang dibeli dan uji gawai fisik tetap gap. [Bukti per tahap](HOSTED_E2E_EXECUTION_V0.6.md). Bukti journey lokal memakai fixture Auth dan logical clock; tidak menggantikan tes hosted. Target tunggal `https://nusa-staging.vercel.app`, Supabase `hedaedikezigythywwsj`. Dunia lokal dan karakter utama pemilik dipertahankan.

## Persiapan

Worker berkala sudah aktif, invokasi otomatis dan audit ledger/inventory terverifikasi. Pemilik menyetujui tiga akun khusus serta transaksi dalam [review konkret](STAGING_E2E_REVIEW_V0.6.md); akun/karakter telah dibuat, runner memakai checkpoint tetap. Tiga anggota diperlukan untuk aktivasi koperasi. Jangan mengambil token dari storage browser, memalsukan JWT hosted, membuat Auth user melalui SQL atau memakai service-role key. Formulir admin Supabase menyediakan konfirmasi otomatis per akun tanpa mengirim email; konfirmasi global tetap aktif.

Login melalui UI resmi atau password grant Supabase menggunakan kredensial uji yang disimpan privat di perangkat operator. Runner menyimpan token hanya di memori proses dan mengirimnya ke Supabase/origin staging tetap; tidak masuk argumen command, transcript, screenshot atau artefak hasil. Login UI memakai pengelolaan sesi SDK normal browser, tanpa mengambil tokennya; setelah verifikasi gunakan logout scope local. Jika memakai alat otomatis, periksa identitas ketiga pemain sebelum mutasi dan gunakan checkpoint/idempotency key tetap agar kelanjutan tes tidak membuat karakter/bisnis/koperasi ganda.

## Langkah dan bukti

| Langkah GDD | Tindakan melalui API/UI pemain | Bukti yang wajib dicatat |
| --- | --- | --- |
| 1. Karakter/domisili | Tiga pemain membuat karakter Sumberjati | Actor ID dan region, tanpa email/token |
| 2. Kerja/upah | Pemain pertama menerima satu pekerjaan NPC; tunggu deadline asli sekitar lima menit | Contract ID, due/completed time, satu jurnal upah dan perubahan cash; pemanggilan ulang tidak menggandakan pembayaran |
| 3. Bahan/produksi GRAIN | Buat bisnis resep GRAIN dengan modal dan biaya registrasi normal; periksa aturan serta resource yang dibutuhkan, lalu satu batch | Business/job ID, modal dari wallet sah, reservasi/pengurangan resource, output GRAIN setelah sekitar 20 menit |
| 4. Jual GRAIN | Pasang sell order dari inventory bisnis; beli dari pemain kedua dengan order biasa | Order/trade IDs, quantity, buyer inventory dan seller settlement/fee; barang yang sama tidak dijual dua kali |
| 5. Koperasi/kontribusi | Buat koperasi, dua pemain mengajukan join, pendiri menyetujui; deposit 100 NUS game | Membership aktif tiga orang, debit wallet dan kredit treasury koperasi |
| 6. Proposal fasilitas | Buat keputusan `GOVERNANCE_PROPOSAL` template `MARKET_FACILITY`; dua anggota memilih setuju | Decision/vote IDs serta mandat sesuai quorum/deadline |
| 7. Prosedur desa | Anggota meneruskan mandat yang sah; tunggu peninjauan NPC caretaker | Proposal ID, audit review/approval; tidak grant office atau memaksa approval SQL |
| 8. Resource proyek | Tunggu procurement/pembiayaan dan labor dari mekanisme normal | Project ID, funding journal, material movements dan labor reservations; tidak ada stock/money injection |
| 9. Perubahan dunia | Tunggu construction deadline asli, umumnya sekitar satu jam | Completed project, satu benefit infrastruktur/public services, replay tidak menggandakan benefit |
| 10. Dashboard/histori | Buka ekonomi dan pemerintahan dari sesi pemain yang sama, lalu login melalui gawai lain | Histori keputusan/proyek dan nilai dunia sama; audit nol selisih; data bukan local save |

Catatan acceptance yang harus diselesaikan secara jujur: resep GRAIN alpha saat ini memakai WATER serta FARM_LAND/labor, tanpa input barang inventory (`input` kosong). Journey lokal membeli GRAIN untuk menghasilkan FOOD. Tes hosted tidak boleh menyebut alur FOOD sebagai bukti produksi GRAIN, atau mengklaim pembelian barang yang tidak digunakan sebagai konsumsi bahan GRAIN. Catat resource aktual; jika pembelian bahan GRAIN adalah syarat literal, desain input/bahan perlu disepakati dan diimplementasikan sebelum step tersebut diberi status penuh.

## Batas dan hasil

Semua waktu berasal dari server hosted; tidak mengubah due time, epoch, saldo, stok, membership, mandate, office atau status completion melalui SQL. Durasi total lebih dari satu jam adalah konsekuensi deadline game. Uji dapat dilanjutkan dari checkpoint dengan akun dan idempotency key yang sama. Kegagalan tidak memicu reset atau restore dunia.

Artefak hasil hanya berisi actor/aggregate IDs, status, timestamps, request IDs, durasi, invariant agregat dan screenshot tanpa kredensial. Jangan memberi status lulus berdasarkan login/karakter atau snapshot saja. Tetapkan hasil per langkah: `passed`, `failed`, `pending_deadline` atau `blocked_identity`; hasil aktual dan gap acceptance dicatat di [pelaksanaan E2E](HOSTED_E2E_EXECUTION_V0.6.md).
