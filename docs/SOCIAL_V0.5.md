# NUSA Social & Community v0.5 — Alpha lokal

Acuan: [blueprint v0.5](https://chatgpt.com/share/6ae59dbf-ee68-83ec-a159-044c541c542c?ogimg=plain), seluruh 19 bagian di [salinan sumber](sources/nusa-gdd-v0.5.rendered.txt). Dashboard `/community`, backend `apps/api/internal/social`, bridge ekonomi/governance, dan migration `005_social.sql`. Implementasi melanjutkan world dan kewajiban v0.2–v0.4.

## S01 — Identitas, domisili dan relasi

Setiap aktor pemain memiliki profil, tiga skor awal 50 dan satu domisili aktif. `social.residencies` menjadi sumber domisili; cache `economy.actors.region_id` dan riwayat eligibility governance disinkronkan dalam transaksi yang sama. Empat wilayah awal masing-masing mempunyai dua RW dan empat RT; guard database memeriksa hierarki/world/wilayah. Alpha menempatkan warga lama di RT 001 saat aktivasi. Tidak ada pungutan pindah atau bootstrap uang tambahan.

Jeda pindah 24 jam nyata; pejabat aktif tidak dapat pindah. Pindah antarwilayah mengakhiri keanggotaan organisasi lokal yang sudah tidak memenuhi scope, mencabut ruang lama dan mempertahankan riwayat. Organisasi lintas wilayah tetap dapat diikuti. Governance memakai snapshot pemilih per siklus, sehingga pindah tidak menggandakan ballot.

Follow berarah; friend request hanya satu pasangan pending, diterima target; friend disimpan sebagai pasangan kanonis. Keanggotaan organisasi yang disetujui dapat membentuk hubungan profesional. Block berlaku dua arah untuk izin interaksi langsung dan tampilan pesan, membatalkan permintaan serta relasi lain. Relasi, follower, kekayaan dan transfer tidak memberikan reputasi.

## S02 — Feed, percakapan dan moderasi

Ruang RT/RW mengikuti domisili saat ini. Feed wilayah dapat dibaca warga terautentikasi yang berkunjung; menulis memerlukan domisili wilayah tersebut. Ruang organisasi memerlukan keanggotaan aktif. DM mempunyai peserta eksplisit dan hanya dapat dibuka untuk teman/rekan profesional yang mengizinkan DM serta tidak saling memblokir.

Riwayat disimpan di PostgreSQL, dibaca 50 pesan per permintaan dengan cursor `after=sequence`. UI menghapus pesan ruang lama ketika berpindah ruang dan mengabaikan respons request lama. Teks dirender sebagai teks React, tidak sebagai HTML. Batas enam pesan/menit dan lima laporan/menit per karakter. Teks asli immutable; hide/mute tidak mengubah isi asli. Berita sistem terpisah dari konten pemain dan berasal dari event feed tercatat.

Alpha lokal memakai **authorized SSE** untuk pemberitahuan urutan pesan, lalu mengambil riwayat lewat API berizin. Server mengecek sesi, karakter aktif dan akses ruang setiap detik; mengirim `access.revoked` dan menutup koneksi bila akses hilang. Koneksi berakhir setiap 15 detik dan tersambung kembali. Ini adapter lokal; **Supabase private Broadcast belum dikonfigurasi**. SSE tidak mengirim isi DM ke outbox publik.

Pengurus organisasi hanya meninjau laporan ruang organisasinya. Moderator global harus diprovisikan operator; tidak ada endpoint self-promotion. Moderator tidak dapat menjelajah DM. Izin khusus `review_private` hanya mengizinkan review bukti pesan dalam kasus laporan yang sudah ada, dengan alasan dan audit. Tindakan yang tersedia: menolak laporan, menyembunyikan pesan, atau mute satu jam pada ruang itu. Laporan sendiri tidak mengurangi reputasi.

Bahasa UI Indonesia/Inggris terpisah dari bahasa pesan. Terjemahan opsional **disediakan penulis**, disimpan terpisah dan diberi label. Pembaca meminta versi yang tersedia; teks asli tetap terlihat. Provider terjemahan mesin belum tersambung.

## S03 — Organisasi dan koperasi

Jenis: komunitas, koperasi, asosiasi profesi, pendidikan/budaya. Scope: satu wilayah atau lintas wilayah. Pendiri mendapat mandat ketua 90 hari. Organisasi berstatus pendaftaran sampai tiga karakter warga yang sah menjadi anggota aktif; tidak ada NPC atau akun tambahan yang dibuat untuk memenuhi syarat. Batas alpha lima organisasi/karakter dan kapasitas 3–50.

Kas organisasi memakai aktor ekonomi dan akun tersendiri dengan saldo awal nol. Kontribusi uang memakai ledger; barang memakai inventory movement dan stock nyata pemain/usaha miliknya. Bukti deposit immutable. Anggota dapat membaca kas, escrow, gudang, order, shipment dan jejak keputusan organisasinya; pengunjung hanya membaca ringkasan publik.

Jenis mandat anggota:

| Mandat | Eksekusi |
|---|---|
| `APPOINT` | Anggota mengeksekusi keputusan pengangkatan ketua/bendahara/moderator dengan masa tugas 90 hari |
| `SPEND` | Bendahara membayar penerima yang sudah ditetapkan |
| `MARKET_ORDER` | Bendahara mengirim order koperasi ke order book ekonomi yang sama |
| `SHIPMENT` | Bendahara mengirim barang dengan rute, versi dan tarif tersimpan |
| `GOVERNANCE_PROPOSAL` | Meneruskan usulan melalui pengusul warga dan prosedur governance biasa |

Daftar pemilih disnapshot. Dua suara setuju dan mayoritas mutlak daftar pemilih diperlukan; penerima manfaat pembayaran dikecualikan. Voting dua menit. Persetujuan transaksi mencadangkan uang/barang; mandat kedaluwarsa 24 jam dan worker mengembalikan cadangan. Eksekutor keuangan harus bendahara aktif, berbeda dari pengusul dan penerima manfaat/pemilik usaha penerima. Retry tidak mengulangi transaksi. Pengangkatan pengurus juga harus melalui keputusan anggota; ketua tidak dapat menarik kas sendiri.

Koperasi menggunakan matching, escrow, biaya pasar, reservasi, logistik dan settlement v0.3. Akun organisasi tidak dimiliki personal actor, sehingga endpoint ekonomi pribadi tidak dapat dipakai sebagai jalan pintas. Ketua/moderator tidak memperoleh izin kepala desa, BPD atau kas pemerintah. Usulan organisasi menambah pemeriksaan konflik anggota/pemilik usaha, termasuk riwayat keluar 30 hari.

## S04 — Kegiatan dan bukti kontribusi

Kegiatan dapat diselenggarakan RT/RW/wilayah atau pengurus organisasi aktif. Jadwal mulai 30 detik–7 hari mendatang; maksimum tiga kegiatan terbuka per penyelenggara. UI menawarkan mulai dalam 1, 5, 30 atau 60 menit. Registrasi saja tidak memenuhi target partisipasi.

| Template | NUS | Barang | Tenaga | Warga berkontribusi minimum | Durasi |
|---|---:|---|---:|---:|---|
| Gotong royong | 100 | 2 LUMBER, 1 TOOLS | 10 | 2 | 5 menit |
| Pertemuan warga | 0 | — | 10 | 2 | 5 menit |
| Pelatihan | 100 | 2 FOOD | 10 | 2 | 5 menit |
| Festival | 200 | 5 FOOD | 15 | 3 | 10 menit |
| Bantuan komunitas | 200 | 5 FOOD, 1 TOOLS | 10 | 2 | 5 menit |

Dana/barang masuk aktor penampung kegiatan terpisah. Kontribusi tidak boleh melampaui sisa target. Satu job tenaga/karakter/kegiatan memberi lima poin setelah dua menit nyata; tidak dapat berjalan bersamaan dengan pekerjaan ekonomi atau padat karya publik. Worker memulihkan job jatuh tempo dari database.

Sukses memerlukan seluruh kebutuhan dan jumlah karakter yang benar-benar berkontribusi. Barang baru dikonsumsi setelah verifikasi, dana yang digunakan masuk household wilayah, dan gotong royong menambah public services satu kali. Kontributor mendapat Civic Contribution +2; kegiatan organisasi juga dapat memberi Social Trust +1. Satu bukti sumber tidak dapat memberi reward dua kali. Kegiatan yang gagal pada deadline mengembalikan seluruh uang/barang ke sumbernya dan tidak memberi reward. Pembatalan manual hanya sebelum mulai. Biaya dan dampak adalah parameter alpha, bukan penilaian keseimbangan jangka panjang.

## S05 — Reputasi terverifikasi

Tiga dimensi 0–100 dengan awal 50: Social Trust, Economic Reliability, Civic Contribution. Sumber yang diaktifkan:

- Kegiatan berhasil dan bukti kontribusi sah: Civic +2; Trust +1 untuk kewajiban kegiatan organisasi.
- Kontrak ekonomi selesai dengan jurnal payroll sah: Economic Reliability +1.
- Padat karya dibayar: Civic +2.
- Proyek publik selesai dan diverifikasi, untuk pengusul sah: Civic +3.

Reward hanya berasal dari layanan internal yang memeriksa bukti database, tidak dari endpoint client. Unique source/actor/dimension mencegah duplikasi. Total kenaikan maksimum +10 per hari UTC; interaksi pasangan yang sama maksimum +2 per dimensi dalam tujuh hari. Catch-up sumber kontrak/proyek diproses menurut waktu penyelesaian, bukan urutan UUID. Catatan menyimpan delta diminta, delta diterapkan dan alasan cap. Transfer, perdagangan biasa, likes, followers, pendaftaran dan laporan belum ditinjau tidak memberi poin.

Skor kandidat governance mengambil rata-rata Trust/Economic dan Civic pada snapshot kandidat; bobot/komponen governance lainnya tetap memakai ruleset v0.4. Kepercayaan terhadap pemerintah dan reputasi karakter tetap terpisah. Penurunan reputasi karena wanprestasi/penyalahgunaan jabatan, banding, reversal dan decay jangka panjang belum diaktifkan; tidak ada pemotongan otomatis atas laporan.

## S06–S07 — Indikator dan integrasi

Empat indikator sosial tersendiri: cohesion, participation, satisfaction, local trust. Setiap tick enam jam mengambil kondisi welfare, bukti kegiatan dan skor warga, memakai smoothing 20% dengan perubahan maksimum lima poin/tick, lalu menyimpan history. Partisipasi alpha memakai baseline dan jumlah kontributor unik terverifikasi; rumus/coefficient ada di `worker.go` dan `model.go`. Cohesion menimbang trust 35%, participation 30%, satisfaction 20%, keberhasilan kegiatan 15%.

NPC tetap berupa cohort agregat, termasuk 10.100 warga dunia. Tidak ada bot chat, akun anggota palsu, mint uang atau penambahan barang akibat aktivitas sosial NPC. Event organisasi tidak dapat membelanjakan kas pemerintah. Usulan yang membutuhkan anggaran negara tetap melalui musyawarah, otorisasi, pengadaan, pembayaran dan verifikasi governance. Tick world → ekonomi → governance → sosial berada dalam transaksi world yang sama; worker kegiatan memakai lock world yang sama.

## API

Semua `/v1/social` memerlukan sesi HttpOnly dan karakter aktif. Mutasi POST memerlukan Origin lokal, JSON, `X-CSRF-Token`, `Idempotency-Key`, batas body 16 KiB dan izin aktual. Read model root memakai snapshot repeatable-read. Endpoint utama:

| Kelompok | Endpoint |
|---|---|
| Snapshot/profil | `GET /v1/social`, `GET /profiles/{id}`, `POST /profile`, `POST /residency` |
| Relasi | `GET /me/relationships`, `POST /follows`, `/blocks`, `/friend-requests`, `/friend-requests/{id}/accept` |
| Domisili/reputasi | `GET /neighborhoods/me`, `/neighborhoods/{id}`, `/me/reputation` (scores + sources) |
| Organisasi | `GET/POST /organizations`, `GET /organizations/{id}`, `GET /organizations/{id}/treasury`, `POST /organizations/{id}/join` |
| Keanggotaan | `POST /organizations/{id}/members/{member}/approve`, `/remove`, `POST /organizations/{id}/leave` |
| Kas/mandat | `POST /organizations/{id}/contributions`, `/organizations/{id}/decisions`, `/decisions/{id}/votes`, `/execute`, `/cancel`, `/organizations/{id}/orders/{order}/cancel` |
| Kegiatan | `GET/POST /events`, `GET /events/{id}/progress`, `POST /events/{id}/register`, `/contribute`, `/cancel` |
| Pesan | `POST /conversations`, `GET /feeds/{spaceId}`, `GET/POST /spaces/{id}/messages`, `GET /spaces/{id}/stream`, `POST /messages/{id}/translations` |
| Moderasi/notifikasi | `POST /reports`, `/reports/{id}/review`, `GET /notifications`, `POST /notifications/{id}/read` |

Path pada tabel selain root memiliki prefix `/v1/social`. Tabel sosial mengaktifkan RLS dan mencabut akses PUBLIC/anon/authenticated; perintah aplikasi melalui backend berizin. Production app role terpisah tetap diperlukan sebelum membuka layanan publik.

## Batas dan pekerjaan berikutnya

Ini alpha lokal, bukan kesiapan layanan publik. Identitas masih onboarding pengujian v0.3; SSO/Character Auth, recovery, anti multi-account, moderator provisioning, roles database produksi, backup/restore dan benchmark pemain belum selesai. Status suspended/dissolved organisasi disiapkan di schema, tetapi workflow pembubaran, pembagian aset, ban/appeal dan rekonsiliasi sengketa belum tersedia. Tidak ada pinjaman, dividen, keluarga/pernikahan, media gambar, bot sosial individual atau platform media sosial penuh.

Realtime produksi memerlukan private Broadcast dan uji beban/revokasi; terjemahan mesin memerlukan provider dan kebijakan data; moderasi lintas wilayah memerlukan operator UI/roles. Sanksi reputasi baru boleh diaktifkan setelah kategori pelanggaran, bukti, review dan banding didefinisikan. Lihat [verifikasi](VERIFICATION_V0.5.md) untuk bukti implementasi saat ini.
