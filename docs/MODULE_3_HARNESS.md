# Harness pemeriksaan dan pengembangan Modul 3

## Pembaruan implementasi 3 Desember 2026

Bagian lain pada dokumen ini mencatat baseline 2 Desember dan tidak semuanya menggambarkan kondisi terbaru. URS `URS_CMMS (1) (1).docx` dan flowchart `CMMS.drawio` kemudian ditemukan dan diperiksa; graphify dijalankan menggunakan Python yang terpasang.

- UI Modul 3 memakai navigasi aplikasi bersama dan memberi label mode simulasi. Ketika backend live gagal, transaksi tidak otomatis dialihkan ke data simulasi. Preview yang tersedia masih menggunakan backend Modul 2 lama, sehingga tampilan Modul 3 di preview adalah simulasi.
- Route maintenance kini meminta sesi. Akses ke WO dan operasi jadwal tertentu memeriksa scope aset; verifikasi dan penutupan juga memeriksa role serta izin verifikasi. Ini belum membuktikan kelengkapan RBAC dan audit untuk semua route atau modul lain.
- Pengujian sebelumnya pada PostgreSQL sementara membuktikan alur breakdown hingga WO terverifikasi dan tertutup, lalu dapat dibaca melalui handler Kartu Mesin dan dashboard. Pengujian memakai tabel sementara dan identitas fiktif; bukan uji UI end-to-end, skema penuh atau UAT.
- Migrasi baru `008_pm_reschedule_history.sql` mencatat setiap perubahan jadwal PM, termasuk tanggal lama dan baru, alasan dan pengguna. Migrasi 001–008 berhasil diterapkan pada database QA baru yang terisolasi. Uji PostgreSQL menggunakan tabel sementara berhasil untuk dua perubahan beruntun dan rollback ketika penyimpanan gagal; tampilan riwayat juga dicoba dalam mode simulasi. Migrasi harus diterapkan pada database uji sebelum mencoba backend terbaru; perubahan lama yang sudah tertimpa tidak dapat direkonstruksi. Migrasi ini belum diterapkan pada database kerja.
- Foto sebelum dan sesudah terkait ke laporan breakdown serta WO melalui migrasi `009_breakdown_photos.sql`. File foto disimpan dalam PostgreSQL, dibatasi 5 MiB dan memerlukan akses ke aset terkait. Mode simulasi hanya menyimpan foto sementara pada halaman. Preview saat ini belum menjalankan backend Modul 3 terbaru; migrasi 009 belum diterapkan pada database kerja. Kamera memerlukan izin browser dan konteks aman (localhost atau HTTPS); uji perangkat fisik dan integrasi penyimpanan produksi masih diperlukan.
- Sistem persediaan perusahaan, notifikasi, alur konfirmasi aset kembali aktif, beberapa aturan akses serta pengujian lintas divisi masih memerlukan pekerjaan dan keputusan. Stok lokal/pilot bukan transaksi resmi perusahaan.

Tanggal pemeriksaan: 2 Desember 2026. Status: baseline sementara, bukan persetujuan kebutuhan atau bukti kesiapan produksi. Tidak ada fitur bisnis yang diubah. Branch saat pemeriksaan: `feat/module-2-assets-machine-card`; banyak perubahan sudah staged dan unstaged. Jangan mengubah, menimpa, atau memindahkannya tanpa arahan pemilik.

## Sumber dan batasan

- `docs/URS_TRACEABILITY_MATRIX.md` bagian 4: pemetaan 4.1–4.12, merupakan dokumen turunan; URS lengkap dan flowchart operasional belum ditemukan pada salinan proyek yang diperiksa. Status persetujuan dokumen turunan perlu dikonfirmasi.
- `docs/ARCHITECTURE.md` dan `docs/TEAM_WORKFLOW.md`: arsitektur, kepemilikan file dan kerja lintas modul. `database/migrations/003_maintenance_operations.sql`: skema rencana; keberadaan migrasi bukan bukti sudah diterapkan.
- `graphify-out/graph.json` tersedia, namun `graphify query` gagal: perintah tidak dikenali. `py -m graphify --help` gagal: Python tidak ditemukan oleh launcher. Laporan `graphify-out/GRAPH_REPORT.md` digunakan untuk navigasi terbatas; commit di laporan cocok dengan HEAD `1b38bcfd`, tetapi tidak membuktikan graph mencakup perubahan working tree.
- Pengamatan kode bukan bukti pengujian sistem menyeluruh. Jangan gunakan pilot untuk menyimpulkan integrasi database, autentikasi, atau kebutuhan telah disetujui.

## Peta kebutuhan dan bukti

| Area / rujukan matriks | Bukti kode / lokasi | Status dan pemeriksaan berikutnya |
| --- | --- | --- |
| Breakdown 4.1 | `maintenance/handler.go`, `models.go`, `service.go`; `frontend/src/features/maintenance/BreakdownTab.tsx` | Ada API, kategori masalah dan kondisi operasi. Jenis breakdown yang diwajibkan belum terverifikasi terhadap URS/flowchart lengkap; uji penyimpanan dan batasan setelah klasifikasi disepakati. |
| WO dan ETA 4.2–4.3 | `maintenance/handler.go`, `models.go`, `postgres_repo.go`, `WorkOrdersTab.tsx` | Ada route WO, ETA dan eksekusi serta query riwayat ETA. Uji menyimpan, membaca ulang, histori perubahan dan hak akses. |
| PM 4.4–4.5 | `maintenance/handler.go`, `postgres_repo.go`, `PreventiveMaintenanceTab.tsx`; migrasi 003 | Ada rencana, jadwal, reschedule dan start. Matriks menyebut tahunan; hubungan master plan yang berlaku dan memasukkan jadwal bulan sebelumnya belum terbukti. Konfirmasi lalu uji. |
| Inspeksi 4.6–4.7 | `maintenance/models.go`, `handler.go`, `InspectionAndPartsTab.tsx` | Enum harian/mingguan/bulanan tersedia, termasuk frekuensi tambahan. Uji pembuatan, pelaksanaan dan hasil untuk ketiga periode; konfirmasi frekuensi tambahan. |
| WR/WO dan status 4.2, 4.8, 4.11–4.12 | `maintenance/models.go`, `handler.go`, `state_machine.go`, `service.go` | Referensi WR ada pada model; route WR terpisah tidak terlihat dalam daftar route maintenance. WAITING_PART, REWORK dan CLOSED ada pada kode; alur transisi dan persetujuan harus diuji. Matriks menyebut verifikasi supervisor, belum membuktikan urutan supervisor–manager. |
| Spare part dan biaya 4.8–4.9 | `maintenance/postgres_repo.go`, migrasi 003, `InspectionAndPartsTab.tsx` | Ada query stok, transaksi material, perubahan stok lokal dan biaya; hubungan ke sistem persediaan perusahaan dan aturan rekonsiliasi belum dibuktikan. Hindari koneksi sistem aktual. |
| Kartu mesin dan dashboard 3.4, 4.12, 2.4–2.6 | `backend/internal/modules/assets/query_card.go`, `dashboard/repository.go`, `maintenance/postgres_repo.go` | Query kartu mesin membaca WO CLOSED yang terverifikasi serta transaksi material; dashboard memiliki query WO/material. Alur dari UI sampai penyajian data yang sama belum diuji end-to-end. |
| Auth, scope dan audit 1.1–1.4 | `backend/internal/router/router.go`, `maintenance/handler.go`, `maintenance/service.go`, `backend/internal/middleware/` | Router memasang handler maintenance; service memiliki fallback identitas pilot. Perlindungan tiap route, role/divisi/area, audit dan larangan akses belum terbukti; prioritas review bersama pemilik core sebelum penggunaan nyata. |

Jalur di kolom kode maintenance mengacu ke `backend/internal/modules/maintenance/` kecuali path lengkap disebutkan; komponen UI mengacu ke `frontend/src/features/maintenance/`.

## Sumber data dan risiko

`frontend/src/features/maintenance/maintenance-api.ts` membuat `pilotStore` di memori dari `pilot-seed.ts`. Pada bootstrap, jika endpoint WO berhasil, `source` menjadi `live` walaupun breakdown, PM, inspeksi atau spare part yang gagal dapat diganti data pilot. `MaintenanceWorkspace.tsx` juga dapat memakai `PILOT_ASSETS` sebagai fallback. Dengan demikian label live tidak membuktikan setiap dataset live. Backend `maintenance/handler.go` memilih repositori PostgreSQL jika DB tersedia dan repositori memori jika tidak; `service.go` juga mempunyai fallback actor pilot. Data memori tidak membuktikan persistensi database. Kondisi runtime aktual dan persyaratan deployment perlu diverifikasi.

## Pertanyaan yang memblokir keputusan bisnis

1. Mana versi URS lengkap, flowchart dan master plan tahunan yang berlaku, siapa pemilik dan kapan disetujui?
2. Jenis breakdown apa yang dimaksud, definisi dan perlakuan tiap jenis? Apakah `problem_category` atau kondisi operasi sudah sesuai?
3. Apakah WR hanya referensi eksternal atau memiliki pembuatan, status dan persetujuan sendiri? Siapa membuat dan menyetujui WO?
4. Apakah approval pekerjaan harus supervisor lalu manager, siapa pada setiap divisi, dan kapan rework/close dapat dilakukan? Matriks hanya menyebut verifikasi supervisor; jangan menyimpulkan konflik final sebelum melihat URS/flowchart.
5. Apa mekanisme memasukkan jadwal bulan sebelumnya, sumber, otorisasi, riwayat, dan pencegahan duplikasi? Apakah memang tercakup versi URS yang berlaku?
6. Apakah seluruh inspeksi harian/mingguan/bulanan membutuhkan WO, checklist dan tindak lanjut yang sama? Siapa menentukan ambang dan bolehkah frekuensi lain digunakan?
7. Sumber kebenaran stok dan biaya, hak mengubah stok, pemakaian/pengembalian, integrasi inventory dan kondisi stale apa yang disetujui?
8. Status dan aturan tampilan history, koreksi, biaya, audit dan data lintas empat divisi apa yang disetujui?

## Backlog berurutan dan kriteria selesai

0. **Kunci kebutuhan dan kepemilikan.** Dapatkan sumber berlaku, bandingkan matriks dan kode, dokumentasikan keputusan dan PIC setiap pertanyaan; belum dijawab tetap terbuka.
1. **Lingkungan uji aman dan baseline.** Tim menentukan branch/lingkungan tanpa memindahkannya otomatis; database dan akun uji terisolasi dengan data fiktif; jalankan pemeriksaan yang tersedia dan simpan hasil serta versi. Tidak menyentuh .env nyata atau sistem luar.
2. **Identitas, sumber data dan hak akses.** Dengan pemilik core, uji peran/divisi/area, operasi diizinkan/ditolak, actor dan audit. Uji perilaku pilot, campuran dan backend mati secara eksplisit; pengguna harus dapat membedakan sumber setiap dataset sebelum penggunaan operasional.
3. **Aset → breakdown → WO → ETA.** Berdasarkan definisi yang disetujui, catat laporan dan WO pada aset uji, ubah ETA, restart backend lalu baca ulang dan cocokkan histori; pastikan akses antar divisi ditolak sesuai aturan disetujui.
4. **PM dan inspeksi.** Uji master tahunan, penjadwalan, reschedule dan mulai pekerjaan; uji frekuensi inspeksi harian/mingguan/bulanan, hasil normal dan abnormal. Tambahkan kasus bulan sebelumnya hanya setelah diputuskan.
5. **Material, status dan approval.** Uji kekurangan material, waiting part, issue/return dan biaya tanpa pencatatan ganda; uji urutan approval yang telah disahkan, rework, penolakan transisi ilegal dan closed. Catat perbedaan dari sistem persediaan jika belum terhubung.
6. **Integrasi riwayat dan dashboard.** Pada DB uji, tutup WO terverifikasi, cocokkan aset/nomor WO/biaya/transaksi pada kartu mesin dan dashboard; pastikan rollback saat penutupan gagal dan tidak membuat catatan ganda. Koordinasi owner masing-masing.
7. **UAT empat divisi.** Skenario dan ekspektasi disetujui pengguna domain; hasil tes, masalah terbuka dan keputusan go/no-go terdokumentasi. Keberadaan UI tidak dihitung sebagai lulus.

## Skenario uji aman

Gunakan aset, pengguna tiap peran/divisi, spare part, jadwal PM dan hasil inspeksi fiktif di database sementara terisolasi; jangan pakai data atau kredensial perusahaan, produksi, server bersama, layanan eksternal, atau backup aktual. Validasi target database dan namespace bersama pemilik lingkungan sebelum mutasi.

- Breakdown aset A → WO → ubah ETA dua kali → catat pekerjaan → simulasikan stok tidak cukup → waiting part → catat material setelah tersedia → submit → rework dengan alasan → verifikasi sesuai keputusan → close → baca kartu mesin dan dashboard. Uji restart dan cocokkan database, API dan UI.
- PM tahunan aset B → jadwal → reschedule dengan alasan → mulai → checklist → verifikasi dan close; uji duplikasi dan rollback. Kasus carry-over menunggu keputusan domain.
- Inspeksi harian, mingguan dan bulanan pada aset C dengan contoh normal dan abnormal; periksa hasil, akses, histori dan tindak lanjut yang disetujui.
- Role tidak berwenang, scope divisi salah, identitas tidak ada, permintaan ganda, konflik versi, backend tidak tersedia, dan kegagalan satu endpoint pada bootstrap: catat hasil yang sebenarnya, pastikan data pilot tidak dianggap produksi.

## Perintah dan bukti pemeriksaan

Perintah yang benar-benar tercantum dalam proyek: di `backend/`, `go test -v ./...` (Makefile; `go test ./...` juga disebut `docs/TEAM_WORKFLOW.md`); di `frontend/`, `npm run typecheck`, `npm run lint`, `npm run build` (`package.json`). Tidak ada script `test` frontend pada package tersebut. Ada file `maintenance/maintenance_test.go`, `maintenance/postgres_repo_test.go` dan `dashboard/repository_integration_test.go`; baca setup dan target database sebelum menjalankannya. Jangan mengasumsikan test dengan kata integration sudah menguji PostgreSQL nyata.

Pada lingkungan pemeriksaan ini `graphify query` gagal karena command tidak dikenali; `py -m graphify --help` gagal karena Python tidak terpasang menurut launcher. Hasil aktual `go test ./...`, `npm run typecheck`, dan `npm run lint` dilaporkan pada hasil pemeriksaan; bila executable tidak tersedia, pasang/konfigurasikan hanya setelah koordinasi. Build dan integrasi belum dijalankan karena lingkungan belum tervalidasi dan dapat menghasilkan artefak atau menyentuh layanan. Jangan menjalankan `make migrate`, `make up`, atau restore terhadap lingkungan yang belum dinyatakan terisolasi.

## Aturan kerja dan pelaporan hambatan

Sebelum mengubah file, periksa branch dan status, baca kode pemanggil/tes, dan pisahkan perubahan sendiri dari pekerjaan yang sudah ada. Folder maintenance dan migrasi 003 adalah track Modul 3; file assets, dashboard, core/middleware, router, kontrak dan migrasi bersama memerlukan koordinasi dengan pemilik terkait sesuai `docs/ARCHITECTURE.md` dan `docs/TEAM_WORKFLOW.md`. Jangan ubah migrasi yang sudah diterapkan tanpa strategi migrasi disepakati. Jangan reset, stash, checkout, commit, merge, push atau menimpa pekerjaan orang lain tanpa instruksi.

Untuk setiap hambatan catat: kebutuhan dan sumber/versi, dampak pada empat divisi dan data, bukti file/baris atau hasil tes tanpa rahasia, langkah reproduksi aman, opsi/pertanyaan, PIC dan status. Jangan membuat keputusan domain diam-diam. Setelah modifikasi kode kelak, jalankan `graphify update .` sesuai instruksi proyek bila tersedia; laporkan bila gagal.
