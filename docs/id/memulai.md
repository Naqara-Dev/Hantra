# Memulai

1. **Buka Hantra.** Pilih bahasa, pastikan Docker berjalan, pilih cara membuka
   vault (keychain sistem atau passphrase), lalu unduh mesin deploy.
2. **Tambah server.** Ketik IP VPS kamu. Hantra membuat kunci akses khusus
   untuk server itu. Konfirmasi sidik jari server, lalu ketik password root
   sekali supaya Hantra bisa memasang kuncinya. Password tidak pernah disimpan.
   Kalau mau, tempel saja perintah satu baris ke konsol web provider.
3. **Tambah proyek.** Ketik path foldernya, pilih salah satu proyek yang
   ditemukan Hantra di komputermu, atau tempel URL git (link dari browser juga
   bisa). Hantra mendeteksi framework dan port. Pilih server dan, kalau ada,
   domain.
4. **Arahkan domain.** Buat record A untuk domain dengan nilai IP server.
   Hantra mengeceknya sebelum deploy pertama.
5. **Isi env dan rahasia** di tab Env & rahasia milik proyek, atau impor file
   `.env` yang ditemukan Hantra di folder proyek. Tandai yang sensitif sebagai
   rahasia: nilainya masuk ke vault terenkripsi dan tidak pernah muncul di log.
6. **Deploy.** Deploy pertama menyiapkan server dan butuh beberapa menit.
   Deploy berikutnya hanya mengirim bagian yang berubah.

## Sudah pakai Kamal?

Kalau proyekmu sudah punya `config/deploy.yml` sendiri, Hantra menawarkan untuk
memakainya: env, nama rahasia, nama app, domain, dan port. Nilai rahasia
diambil dari `.kamal/secrets` kalau bisa dibaca tanpa menjalankan perintah apa
pun: nilai biasa, `$NAMA` dari file `.env` proyek, atau `$(cat file)` untuk file
di dalam proyek, misalnya `config/master.key`. Nilai yang diambil lewat perintah
password manager dibiarkan kosong untuk kamu isi, dan cek kesiapan akan
menyebutkannya. Nama app tetap sama, jadi Hantra bisa melanjutkan app yang
sudah dijalankan Kamal setelah kamu konfirmasi di deploy pertama.

## Server yang sudah berisi app lain

Hantra membaca apa saja yang ada di server dan menampilkannya di halaman
server: proyek Docker Compose, app Kamal, container lain, dan web server beserta
domain yang dilayaninya. Hantra hanya melihat, tidak pernah menghentikan atau
mengubahnya.

Kalau nginx, Caddy, atau Apache sudah memegang port 80 dan 443 untuk situs lain,
jangan dimatikan. Buka pengaturan Traffic web di halaman server lalu pilih
**Di belakang web server yang sudah ada**. kamal-proxy akan mendengarkan di
`127.0.0.1:8080`, hanya bisa dijangkau dari server itu sendiri, dan situs yang
sudah ada tetap jalan. Setelah deploy pertama, salin blok dari Konfigurasi
proyek ke web server kamu lalu reload. Saat itulah traffic domain pindah ke app.
Hantra tidak pernah mengubah web server kamu.

Pengaturan ini hanya bisa diubah selama kamal-proxy belum berjalan di server,
karena memindahkannya akan memutus app di belakangnya.

Kalau port-nya sudah terpakai, Hantra memberi tahu dan mengisikan port kosong
berikutnya. Blok config datang bersama perintah yang mengecek config web server
sebelum reload (`sudo nginx -t && sudo systemctl reload nginx`), jadi salah
ketik tidak akan mematikan situs lain.

### Domain lewat Cloudflare

Domain yang lewat proxy Cloudflare mengarah ke Cloudflare, bukan ke server.
Hantra menerimanya. Yang penting adalah mode SSL/TLS di Cloudflare:

- **HTTPS diurus Hantra** (bawaan): pakai mode **Full (strict)** dan biarkan
  **Always Use HTTPS** mati. Dengan Flexible, Cloudflare menghubungi server
  lewat HTTP biasa, kamal-proxy membelokkannya ke HTTPS, dan situs berputar
  terus (redirect loop). Always Use HTTPS membuat kamal-proxy tidak bisa
  mengambil sertifikat.
- **Di belakang web server yang sudah ada**: blok dari Hantra membaca status
  HTTPS dan IP pengunjung dari Cloudflare, jadi jalan dengan Flexible maupun
  Full (strict).

Mode SSL berlaku untuk seluruh domain di Cloudflare. Kalau ada situs lain di
domain yang sama, cek dulu sebelum mengubahnya.

Setiap selesai deploy, Hantra membuka alamat situs seperti pengunjung. Kalau
tidak bisa dibuka (redirect loop, error Cloudflare, sertifikat belum ada), panel
deploy menjelaskan sebabnya dan apa yang perlu diubah.

Kalau app yang dipindah memakai database yang dijalankan Docker Compose,
database itu ada di jaringan Compose yang tidak terlihat oleh app dari Kamal.
Sambungkan container database ke jaringan `kamal`
(`docker network connect kamal <container>`) lalu pakai nama container-nya
sebagai host database.

## Kalau ada masalah

Setiap deploy yang gagal menjelaskan apa yang terjadi dan apa yang perlu
dilakukan. Perbaikan yang paling sering punya tombolnya langsung: lepas kunci
deploy yang macet, bersihkan versi lama saat disk penuh, buka log app saat cek
kesehatan gagal, atau tes ulang server.

## File yang ditulis Hantra ke proyekmu

- `config/deploy.yml` dan `.kamal/secrets`, bertanda dibuat oleh Hantra
- `Dockerfile.hantra`, kecuali kamu memakai Dockerfile sendiri
- `.dockerignore`, hanya kalau proyek belum punya

Hantra tidak pernah menimpa file yang bukan buatannya tanpa bertanya dulu, dan
menyimpan cadangan saat mengambil alih config Kamal yang sudah ada.
