# Demo gameplay v0.1 — dokumentasi historis

Playable vertical slice dari [Game Design Blueprint v0.1](https://chatgpt.com/share/6ae4caf8-1688-83ec-886b-57698005599c). MMORPG sosial berbasis teks, terinspirasi kehidupan masyarakat Indonesia. **Ini prototipe fondasi, belum closed alpha dan belum implementasi penuh blueprint.**

**Sejak v0.5.1, `/demo` dialihkan ke beranda terpadu.** Fitur gameplay sudah dilanjutkan pada dunia utama; launcher hanya menjalankan backend relational. Save lama tetap menjadi arsip, dan XP/keahlian dapat dihubungkan dengan bukti sesi lama. Saldo/barang/jabatan prototipe tidak disalin. Lihat [integrasi aktif](UNIFIED_PLAY.md). Perintah dan perilaku di bawah adalah catatan historis v0.1, bukan petunjuk aplikasi saat ini.

## Menjalankan di Windows

Node.js 22+ dan Go 1.25+ diperlukan. Runtime Go portabel yang disiapkan pada workspace ini berada di `.tools/go` dan otomatis ditemukan oleh script.

```powershell
cd D:\NUSA
npm install
npm run dev
```

Buka **http://127.0.0.1:3000/demo**. Gunakan host ini persis karena pemeriksaan Origin di backend. API demo berjalan di `127.0.0.1:8080`; Next.js meneruskan `/api/*` ke API tersebut. Launcher baru juga menjalankan fondasi dunia terpisah pada port 8081.

Tanpa konfigurasi tambahan, karakter memakai identitas lokal dengan cookie bertanda tangan. Dunia disimpan atomik di `.data/world.json`, kunci sesi di `.data/session.key`. Gunakan browser/profil lain untuk mencoba perdagangan antar dua pemain. **Simpan cookie dan session.key** untuk melanjutkan karakter lokal yang sama; mode lokal belum mempunyai pemulihan akun. Jangan mengekspos mode ini ke internet.

## Yang sudah dapat dimainkan

- Onboarding karakter dengan pilihan empat desa/kelurahan, energi, XP, reputasi, keahlian dan inventory.
- Hierarki dunia: Nusantara → Arunika → Tirta Kencana → 2 kecamatan → 4 desa/kelurahan.
- Bertani, bekerja, belajar dan gotong royong. Semua biaya dan hasil ditentukan backend.
- Pasar lokal pemain dan penawaran NPC; barang masuk escrow, pembeli membayar pajak 2% ke kas desa. Penjual bisa menarik sisa lapak.
- Feed warga, koperasi sederhana dan simpanan anggota yang terpisah dari kas desa.
- Proposal pembangunan, dukungan warga, dewan NPC, pengeluaran anggaran dan dampak infrastruktur.
- Pemilihan kepala desa dengan suara pemain dan bobot NPC terbuka; kelurahan tidak memakai pemilihan.
- Tick persisten, cuaca deterministik, produksi/konsumsi stok NPC, penyesuaian harga dan catch-up saat restart.
- UI Indonesia/Inggris dalam dunia yang sama, responsif untuk desktop dan ponsel.
- Ledger transfer uang, idempotency key persisten, otorisasi tindakan dan pembatasan permintaan dasar.

Waktu prototipe sengaja dipercepat: **60 detik = 1 hari simulasi**. Energi pulih 5 per menit nyata. Hak pilih membutuhkan 1 hari domisili. Dewan NPC memproses proyek pada tick berikutnya jika mendapat 1 dukungan pemain, dukungan NPC ≥55%, dan dana cukup; pembangunan selesai 3 hari simulasi kemudian. Ini aturan pengujian gameplay, bukan simulasi aturan pemerintahan Indonesia. Kandidat memerlukan reputasi 15 dan domisili 2 hari. Hasil seri mengikuti urutan pendaftaran. Pemilihan awal berakhir hari 24; siklus pemilihan ulang/masa jabatan belum dibuat.

## Pemeriksaan

Untuk mencoba hasil build web, jalankan `npm run build` lalu `npm run preview`. Ini memakai web production build dengan backend lokal; identitas tetap mengikuti `NUSA_MODE`.

```powershell
npm run typecheck
npm run build
npm run test:api
npm run build:api
```

Tes backend mencakup pembelian bersamaan atas stok terakhir, escrow, rollback, replay transaksi setelah restart, konservasi uang, domisili pemilih, pendanaan dan penyelesaian proyek, privasi view, cookie, Origin, serta penolakan reward dari client. Pengujian Supabase memakai server Auth tiruan. Integrasi Supabase/PostgreSQL nyata perlu diuji dengan proyek milikmu.

## PostgreSQL / Supabase opsional

1. Jalankan `db/migrations/001_world.sql` dengan role migrasi. Tabel tidak membuka policy/izin ke client Supabase.
2. Atur `DATABASE_URL` untuk role backend yang memiliki akses ke tabel tersebut. Gunakan role server khusus; jangan taruh URL ini pada variabel `NEXT_PUBLIC_*`.
3. Atur `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY` dan `SESSION_SECRET` di environment backend. Buat secret acak ≥32 karakter, jangan commit ke Git.
4. Salin variabel `NEXT_PUBLIC_SUPABASE_*` ke `apps/web/.env.local`, lalu build ulang web.
5. Untuk deployment, gunakan `NUSA_MODE=production`, `APP_ORIGIN=https://alamat-aplikasi`, dan `DATABASE_URL`. Startup menolak produksi tanpa database, secret, Supabase dan Origin HTTPS. Backend memverifikasi token di Supabase Auth sebelum membuat sesi game 1 jam. Logout/revokasi Supabase belum membatalkan cookie game lebih awal; session revocation perlu ditambahkan sebelum closed alpha.

`.env.example` merupakan contoh konfigurasi; script **tidak memuat file root `.env` otomatis**. Set environment backend lewat PowerShell, process manager, atau platform hosting. Next.js membaca `.env.local` di `apps/web`.

Adapter PostgreSQL menggunakan **satu row JSONB terkunci per dunia**. Transaksi `SELECT ... FOR UPDATE` menjaga serialisasi antar proses. Ini pilihan eksplisit untuk slice kecil, bukan skema final untuk 100+ pemain. Refaktor ke tabel domain dan partisi ledger ada di roadmap. Mode file hanya untuk satu proses. Jangan ubah `TICK_SECONDS` pada dunia yang sudah berjalan; epoch tick memakai durasi tersebut.

## Struktur

```text
apps/web/               Next.js App Router, React, UI & terjemahan
apps/api/cmd/server/     HTTP server dan worker tick
apps/api/internal/game/  Engine, invariant ekonomi, store, view
apps/api/internal/httpapi/ Cookie, validasi identitas, Origin, endpoint
db/migrations/          Penyimpanan PostgreSQL prototipe
docs/                   Keputusan arsitektur, API dan roadmap
scripts/                Launcher lintas platform
```

Tidak ada deployment cloud, real money, atau kredensial yang dibuat oleh prototipe ini. Manifest web tersedia; offline mode/service worker, push notification dan aplikasi Flutter belum diimplementasikan.
