# Feature Folder: Modul 2 — Data Aset, Spesifikasi Mesin & Kartu Mesin (Track 3)

- **Branch**: `feat/module-2-assets-machine-card`
- **PIC**: Lovi (Teknik Elektro)
- **URS**: `3.1–3.6`
- **Komponen yang dibangun di folder ini**:
  - `AssetTableAndFilter.tsx` (pencarian kode/nama, filter 4 divisi, lokasi, kategori, criticality, status, tombol scan QR)
  - `AssetRegistrationForm.tsx` (form pendaftaran aset + dynamic `technical_specs` per jenis aset + upload manual/datasheet/foto)
  - `MachineSpecView.tsx` (tampilan Spesifikasi Mesin & viewer lampiran teknis)
  - `MachineCardTimeline.tsx` (riwayat kronologis Breakdown/PM/Inspection terverifikasi, riwayat posisi komponen & cetak PDF Kartu Mesin)
  - `AssetDeactivationModal.tsx` (cek WO terbuka & PM aktif + input alasan & tanggal efektif + approval Manager)

## Harness Modul 2

Harness adalah panduan dan uji yang bisa diulang untuk mengecek apakah fitur memenuhi URS. Sebelum mengerjakan satu fitur, pilih nomor URS di [matriks URS](../../../../docs/URS_TRACEABILITY_MATRIX.md#3-modul-2--data-aset--kartu-mesin-track-3--lovi--teknik-elektro). Tulis contoh yang harus berhasil dan contoh yang harus ditolak. Gunakan data contoh di lingkungan uji, lalu simpan hasil aktual beserta status lulus atau gagal.

Perubahan modul berada di folder aset backend, fitur dan halaman aset frontend, serta migrasi `002_assets_machine_card.sql`. Koordinasikan perubahan pada kontrak API, hak akses, dan audit dengan penanggung jawab platform sesuai [pembagian tugas tim](../../../../docs/TEAM_WORKFLOW.md).

| URS | Yang tersedia | Cara memeriksa saat fitur siap |
| --- | --- | --- |
| 3.1 | Halaman aset dan rute daftar masih berupa kerangka. Tabel `assets` tersedia. | Cari aset berdasarkan nama atau kode, gunakan filter divisi, dan pastikan hasil pemindaian QR mengarah ke aset yang benar. |
| 3.2 | Rute `POST /api/v1/assets` mengembalikan `501`. Migrasi mewajibkan `asset_code` unik. | Jalankan uji basis data di bawah, kemudian ulangi skenario melalui API dan formulir saat tersedia. |
| 3.3 | Rute detail masih berupa kerangka. Kolom `technical_specs` dan tabel `asset_documents` tersedia. | Cek bahwa dua jenis aset bisa memiliki parameter yang sesuai dan lampiran tertaut ke aset yang benar. |
| 3.4 | Rute Kartu Mesin masih berupa kerangka. Tabel posisi komponen tersedia. | Cek urutan pekerjaan terverifikasi dan riwayat penggantian komponen untuk satu aset. |
| 3.5 | Kolom `version` dan tabel `asset_change_requests` tersedia. Rute perubahan belum terdaftar. | Cek persetujuan perubahan kritis dan penolakan saat dua orang mengedit versi data yang sama. |
| 3.6 | Rute penonaktifan mengembalikan `501`. Tabel permintaan perubahan mendukung penonaktifan. | Cek penolakan saat ada WO terbuka atau PM aktif, persetujuan untuk aset kritis, dan riwayat setelah penonaktifan. |

Proyek sudah punya [uji rute Go](../../../../backend/internal/router/router_test.go) yang memastikan rute daftar aset dan Kartu Mesin bisa menjawab permintaan `GET`. Pemeriksaan proyek memakai `go test ./...` dari `backend` dan `npm run typecheck` dari `frontend`. Uji basis data di bawah dijalankan terpisah.

### Contoh pertama URS 3.2

Di skema saat ini, `asset_code` adalah kode aset yang dipakai dalam contoh Asset ID. Basis data juga menyimpan UUID internal di kolom `id` dan nilai QR di kolom `qr_code_value`.

| Langkah uji | Hasil yang diharapkan |
| --- | --- |
| Daftarkan motor dengan kode `TEST-M2-001`. | Satu aset tersimpan dengan kode tersebut. |
| Coba daftarkan pompa dari divisi lain dengan kode `TEST-M2-001` dan QR berbeda. | Basis data menolak konflik pada kode aset. Data motor tetap sama dan kode itu masih memiliki tepat satu aset. |
| Ulangi pendaftaran pompa dengan kode `TEST-M2-002`. | Pompa tersimpan dan total menjadi dua aset. |

Jalankan dari folder utama repositori, yaitu folder yang berisi `docker-compose.yml`. Jika PowerShell masih di folder pengguna, pindah dengan `Set-Location -LiteralPath 'C:\jalur\ke\folder-proyek'` dan ganti jalur contoh dengan lokasi proyekmu. Jalankan `Test-Path .\database` dan pastikan hasilnya `True` sebelum menempel blok di bawah.

Pastikan Docker Desktop berjalan dalam mode Linux. Perintah membuat PostgreSQL 16 sementara tanpa port terbuka atau volume data proyek. Folder `database` dipasang hanya untuk dibaca. [Uji SQL](../../../../database/tests/module_2_asset_id.sql) memakai migrasi asli dan membatalkan transaksi setelah pemeriksaan.

```powershell
& {
  $databasePath = (Resolve-Path -LiteralPath '.\database' -ErrorAction Stop).Path
  $setup = @(
    'initdb -D /tmp/cmms-pg -A trust'
    'pg_ctl -D /tmp/cmms-pg -l /tmp/cmms-pg.log -o -k/tmp -w start'
    'createdb cmms_module2_test'
    'psql -X -d cmms_module2_test -f /cmms-db/tests/module_2_asset_id.sql'
    'pg_ctl -D /tmp/cmms-pg -m fast -w stop'
  ) -join ' && '
  docker run --rm --network none --user postgres --tmpfs /var/lib/postgresql/data `
    --mount "type=bind,source=$databasePath,target=/cmms-db,readonly" `
    --env PGHOST=/tmp --entrypoint sh postgres:16-alpine -ec $setup
}
```

Uji lulus jika muncul `LULUS URS 3.2 (database)` dan `$LASTEXITCODE` bernilai `0`. Jika muncul `ERROR`, catat pesan dan langkah yang gagal. Bukti ini mencakup aturan unik di basis data.

### Pemeriksaan API dan formulir setelah kontrak disepakati

Dengan data contoh, jalankan skenario yang sama lewat `POST /api/v1/assets`, lalu lewat formulir. Simpan respons API untuk pendaftaran sukses dan duplikat, hasil baca aset pertama, dan tangkapan layar pesan di formulir. Periksa juga hak akses pendaftar dan catatan audit untuk pendaftaran yang berhasil. Status HTTP `201 Created` untuk keberhasilan dan `409 Conflict` untuk kode duplikat adalah usulan untuk dibahas bersama tim.

Konfirmasikan sumber dan format kode aset, perlakuan huruf besar/kecil dan spasi, keunikan lintas divisi, kolom wajib, serta kapan foto kondisi diminta. Sepakati juga peran dan cakupan divisi yang boleh mendaftar serta format respons dan audit dengan tim platform.
