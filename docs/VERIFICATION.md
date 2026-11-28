# Verifikasi slice v0.1

Dijalankan 31 Oktober 2026, Asia/Bangkok, pada workspace Windows `D:\NUSA`.

- `npm run typecheck`: lulus.
- `npm run build`: lulus, Next.js 16.4.3 dengan React 19.3.1.
- `npm run test:api`: 11 test lulus pada package `game` dan `httpapi`.
- `node scripts/go.mjs vet ./...`: lulus.
- `npm run build:api`: lulus, Go 1.27.3.
- `npm audit --omit=dev --audit-level=high`: 0 vulnerabilities pada saat pemeriksaan.
- HTTP web dan API: 200, mode lokal.

Uji browser manual lewat automation UI:

1. Membuat Arga Pratama di Sumberjati dengan modal awal 1.250 Koin.
2. Panen menambah beras dan XP, serta mengurangi energi.
3. Pekerjaan menambah upah 122 Koin ke dompet.
4. Membeli beras mengurangi saldo 31 Koin + pajak 1 Koin; pajak menambah kas desa.
5. Listing menahan satu beras; membatalkan listing mengembalikan barang itu.
6. Pesan komunitas tersimpan. Bergabung koperasi memindahkan 100 Koin ke dana koperasi.
7. Dukungan usulan tercatat; worker mendanai irigasi 2.400 Koin dan menyelesaikannya setelah 3 hari simulasi. Infrastruktur naik 64 → 72, kepuasan 76 → 81.
8. Suara kepala desa tersimpan pada kandidat pilihan dan tidak dapat dikirim lagi.
9. Bahasa Indonesia/Inggris mengganti teks dan format angka; saldo serta dunia tetap sama. Pesan warga tidak diterjemahkan.
10. Layout diperiksa pada viewport desktop default dan ponsel 390 × 844.
11. Production build web dibuka setelah restart API. Karakter, dompet, koperasi dan proyek selesai tetap tersedia melalui cookie yang sama.
12. Penjelajahan empat wilayah membaca kondisi wilayah yang dipilih.

Screenshot hasil: `artifacts/nusa-desktop.jpg` (file lokal, tidak di-commit).

Belum diverifikasi: PostgreSQL eksternal, Supabase Auth sungguhan, concurrency multi-instance, beban 50–100 pemain, backup/restore PostgreSQL, deployment cloud, dan moderasi. Test Supabase menggunakan HTTP server tiruan. Tes localhost perlu berjalan di luar pembatasan jaringan sandbox.
