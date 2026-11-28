# Alur Ekonomi untuk pemain

Permintaan 9 November 2026: penempatan fitur terasa sejajar dan membingungkan untuk menjual hasil panen atau membeli benih/kebutuhan. Rilis ini menata main halaman Ekonomi berdasarkan tujuan pemain, memakai backend, identitas, saldo, inventory dan pasar yang tersedia.

## Perubahan

- Pilihan awal **Jual hasil panen** dan **Beli benih & kebutuhan** mempunyai warna, ikon dan arah pertukaran berbeda.
- Stok akun dan lokasi barang berada dekat transaksi. Aksi jual pada stok memilih barang/lokasi tersebut.
- Pembelian langsung memakai harga penjual eksternal yang tersedia; penjualan langsung memakai harga pembeli. Akun sendiri dan usaha milik sendiri dikeluarkan dari quote.
- Pesanan beli/penawaran jual memakai harga pilihan pemain dan menjelaskan bahwa sisa dana/barang menunggu pasangan. Pembelian langsung membatalkan sisa yang tidak terisi. Pesan hasil memakai receipt aktual, sehingga nol isi atau pengisian sebagian tidak dianggap penuh.
- Pilihan akun pribadi/usaha, lokasi barang, jumlah, saldo, stok, batas belanja dan biaya pasar dijelaskan sebelum submit.
- Gabah diberi keterangan sebagai benih; stok hasil panen dan barang belian menggunakan inventory yang sama.
- Rincian pembeli/penjual serta daftar pesanan dibuka saat diperlukan. Usaha/pekerjaan, pengiriman dan laporan memakai panel yang bisa dibuka; tautan lama `#business`, `#logistics`, `#ledger`, `#market` dipertahankan.
- Pengiriman mempunyai pilihan asal dan barang sendiri, serta panduan waktu barang bisa dijual di tujuan.
- Indonesia/Inggris tersedia. Parameter `?commodity=GRAIN&intent=sell` atau `intent=buy` mendukung tautan langsung ke tujuan transaksi.

## Batas rilis

Frontend saja ke proyek Vercel `nusa-staging`, team `luksuri-reka`, domain yang tersedia. Kandidat awal `b7becfcb061d46e6bfcaceb67e582b853aa7976f8cdfd70edc81c8b810b9e7b1` dilanjutkan dengan kandidat akhir `fb4476ff2153cbd3270bcbddd8d86336c33d05acb9f263c1c033d6b42346a874`: 70 file web, seluruh 133 file API identik dengan rilis Agriculture Core. Koreksi hasil pemeriksaan browser memperlebar ruang teks kartu, menangani pembukaan panel dari Next Link/tautan berulang pada hash yang sama, dan memperjelas pesan pembatalan. Tidak ada Cloud Build, migrasi, IAM, worker, Scheduler, SMTP atau kontrol biaya baru. Pemulihan frontend menggunakan deployment `dpl_ENnU2KK1qgBuRw9XfNcL6RpVJfPP` jika diperlukan.

Build produksi/TypeScript dan 42 tes JavaScript lulus, termasuk enam tes quote/receipt untuk pencegahan perdagangan akun sendiri, batas harga dan hasil nol/sebagian/menunggu. Build terakhir dengan koreksi navigasi/tata letak juga lulus.

## Hasil rilis dan uji pemain

Deployment akhir `dpl_CyZU2HjtyNX8Jn5UmNehSoku4Mn6` Ready, URL `https://nusa-staging-auyqvlplp-luksuri-reka.vercel.app`, alias `https://nusa-staging.vercel.app`, fungsi `dub1`. Log `artifacts/economy-ux-final-vercel-deploy.log` dan `artifacts/economy-ux-final-vercel-inspect.log`.

Uji UI pada akun khusus E2E Member dimulai dengan 3 gabah dan 1.957 NUS. Pembelian langsung satu gabah pada harga penjual 13 NUS menghasilkan pesan satu unit terbeli di Sumberjati, saldo 1.944 NUS dan stok 4. Penawaran jual satu unit pada harga 13 tidak mempunyai pasangan: UI menyatakan menunggu pembeli, stok tersedia 3, stok menunggu transaksi 1, saldo tetap 1.944. Pembatalan mengembalikan stok menjadi 4, meniadakan stok menunggu dan meninggalkan nol order uji aktif. Tidak ada klaim bahwa penawaran yang belum terisi merupakan pemasukan.

Pemeriksaan berikut juga lulus:

- Tautan beli benih memilih gabah dan tujuan beli; tautan jual pada inventory memilih barang/lokasi dan tujuan jual.
- Tanpa stok atau tanpa pembeli, tindakan dan petunjuk lanjutan sesuai kondisinya.
- Batas saldo dan stok menonaktifkan submit; dana pribadi/usahanya dibedakan.
- Tautan Pengiriman membuka panel, termasuk sesudah panel ditutup dan tautan yang sama diklik ulang.
- Tampilan 684 × 884 (ukuran awal pengguna), ponsel 390 × 844 dan desktop 1280 × 900, Indonesia/Inggris. Tidak ada overflow horizontal dokumen pada pemeriksaan ponsel/desktop. Ini uji viewport browser, bukan perangkat fisik.
- Akun uji yang semula terbuka, E2E Farmer, sudah dikembalikan. Tidak ada mutasi pada akun utama. Override viewport dibersihkan.
- Enam smoke check hosted lulus, termasuk invariant jurnal/saldo/inventory nol selisih, outbox nol dan penolakan akses tanpa identitas/izin yang sesuai.

Bukti aktual `artifacts/economy-ux-execution.json`, `artifacts/economy-ux-ui-check.json`, `artifacts/economy-ux-web-tests.log`, serta screenshot ID/EN pada artifacts. Uji transaksi berlangsung pada deployment awal; koreksi akhir menyentuh navigasi, tata letak dan teks pembatalan dengan kode quote/receipt yang sama. Pemeriksaan akhir layout/navigasi dijalankan pada deployment akhir.
