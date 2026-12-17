# Portal web

Portal web membuka Hantra lewat browser: di HP, tablet, atau komputer lain.
Tampilannya sama persis, karena disajikan langsung oleh Hantra.

## Menyalakan

1. Buka **Pengaturan, Portal web**.
2. Pilih siapa yang boleh membuka:
   - **Komputer ini**: hanya komputer tempat Hantra berjalan, di
     `http://localhost:7420`.
   - **Jaringan dan VPN**: HP dan komputer di Wi-Fi yang sama, jaringan kantor,
     atau Tailscale, lewat HTTPS.
3. Buat password, minimal 10 karakter. Password ini dipakai untuk masuk dari
   browser.
4. Buka salah satu alamat yang muncul di Pengaturan.

Di mode **Jaringan dan VPN**, browser akan memberi peringatan soal sertifikat
saat pertama kali, karena sertifikatnya dibuat sendiri oleh Hantra. Pengaturan
menampilkan sidik jari SHA-256 sertifikat itu. Pastikan browser menampilkan
sidik jari yang sama, lalu lanjutkan.

## Buka dari mana saja

Pilih cara yang paling cocok.

### Tailscale (paling gampang)

[Tailscale](https://tailscale.com) menghubungkan perangkat kamu secara pribadi,
gratis untuk pemakaian pribadi.

1. Pasang Tailscale di komputer yang menjalankan Hantra dan di HP, lalu masuk
   dengan akun yang sama di keduanya.
2. Di Hantra, pilih **Jaringan dan VPN**.
3. Di HP, buka alamat `https://100.x.y.z:7420` yang muncul di Pengaturan.

Tidak ada yang terbuka ke internet. Hanya perangkat kamu sendiri yang bisa
terhubung.

Mau sertifikat asli dan nama yang rapi? Biarkan di **Komputer ini** lalu
jalankan `tailscale serve --bg 7420`. Lalu tambahkan nama yang muncul,
`<mesin>.<tailnet>.ts.net`, di **Opsi lain, Nama host tambahan**. HP kamu
tinggal membuka `https://<mesin>.<tailnet>.ts.net`. Hantra menolak nama yang
belum didaftarkan, jadi langkah ini wajib.

### Mesin yang selalu menyala

Laptop bisa tidur, server rumahan atau mini PC tidak. Pasang versi tanpa
jendela (headless) di sana dan jalankan portal sebagai service:

```sh
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh -s -- --server --service
hantra password
```

Atau jalankan manual:

```sh
hantra password
hantra serve -network
```

Mesin itu yang membangun image aplikasimu, jadi perlu Docker. Proyek diambil
dari git atau dari Docker image. Kalau memakai folder, artinya folder di mesin
itu.

Opsi `hantra serve`:

| Flag | Arti |
| --- | --- |
| `-network` | Izinkan perangkat lain terhubung, lewat HTTPS |
| `-port 7420` | Port yang dipakai |
| `-addr 10.0.0.5:7420` | Hanya mendengarkan di satu alamat |
| `-tls-cert` dan `-tls-key` | Pakai sertifikat sendiri, bukan buatan Hantra |
| `-host hantra.example.com` | Nama yang dipakai lewat proxy atau tunnel (boleh diulang) |
| `-no-tls` | HTTP biasa di luar komputer ini, hanya di belakang proxy TLS atau VPN |

### Tunnel atau reverse proxy

Cloudflare Tunnel, Tailscale Funnel, Caddy, atau nginx bisa memasang portal di
domain kamu sendiri. Biarkan Hantra di **Komputer ini** (atau `hantra serve`
tanpa `-network`), arahkan tunnel ke `http://localhost:7420`, lalu tambahkan
nama publiknya di **Opsi lain, Nama host tambahan** (atau `-host`). Permintaan
untuk nama lain akan ditolak.

Membuka portal ke internet publik adalah pilihanmu. Password, pembatasan
percobaan, dan HTTPS melindunginya, tapi VPN seperti Tailscale membuatnya tidak
terlihat sama sekali, jadi lebih aman lagi.

## Yang bisa dan tidak bisa dilakukan lewat portal

Semua pekerjaan harian bisa: proyek, server, env dan rahasia, pengecekan
kesiapan, deploy, rollback, restart, riwayat, dan log langsung.

Beberapa hal tetap hanya di komputer yang menjalankan Hantra:

- Melihat atau menyalin nilai rahasia yang sudah disimpan. Kamu tetap bisa
  menggantinya.
- Pemilih file bawaan sistem. Di browser, kamu mengunggah file kunci atau
  `.env`, dan mengetik path folder.
- Mengubah pengaturan portal itu sendiri dan akses asisten AI.

## Keamanan

- Password disimpan sebagai hash Argon2id, tidak pernah sebagai teks biasa.
- Sesi hanya ada di memori, berakhir setelah 12 jam tidak dipakai atau 7 hari
  total, dan langsung berakhir saat password diganti atau kamu menekan
  **Keluarkan semua**.
- Setelah 5 kali salah password dari satu alamat, setiap percobaan harus
  menunggu lebih lama, sampai 15 menit. Setiap pengecekan butuh minimal 400 ms
  dan berjalan satu per satu.
- Cookie memakai `HttpOnly` dan `SameSite=Strict`, plus `Secure` lewat HTTPS.
- Permintaan dari situs lain ditolak. Di mode **Komputer ini**, nama host yang
  tidak dikenal juga ditolak, sehingga serangan DNS rebinding terblokir.
- Content Security Policy ketat, tidak bisa dibingkai situs lain, tanpa
  referrer.
- Pengaturan menampilkan setiap perangkat yang sedang masuk, lengkap dengan
  alamat dan aktivitas terakhirnya.
