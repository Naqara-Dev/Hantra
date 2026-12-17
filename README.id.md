<div align="center">

<img src="build/appicon.png" width="96" alt="Hantra" />

# Hantra

**Build di lokal. Kirim ke mana saja.**

Aplikasi desktop kecil untuk deploy aplikasi web ke VPS sendiri, alternatif Vercel atau Heroku tanpa ribet.
Tidak perlu terminal, YAML, atau registry, dan tidak ada tagihan platform bulanan.

[Instalasi](#instalasi) &nbsp;|&nbsp; [Fitur](#fitur) &nbsp;|&nbsp; [Portal web](#portal-web) &nbsp;|&nbsp; [Cara kerja](#cara-kerja) &nbsp;|&nbsp; [Keamanan](#keamanan) &nbsp;|&nbsp; [Asisten AI](#asisten-ai) &nbsp;|&nbsp; [Pengembangan](#pengembangan)

[English](README.md) &nbsp;|&nbsp; **Bahasa Indonesia**

<img src="docs/assets/deploy.gif" alt="Deploy proyek Next.js dengan Hantra: build, kirim, jalankan, health check, selesai" width="860" />

</div>

## Kenapa Hantra

Platform hosting bikin deploy jadi gampang, lalu menagih untuk setiap app, seat, dan gigabyte.
VPS seharga $5 bisa menjalankan belasan app, tapi untuk sampai ke sana kamu harus berurusan
dengan Dockerfile, SSH key, registry, reverse proxy, TLS, dan YAML yang tidak ada habisnya.

Hantra mengerjakan bagian itu untukmu. Pilih folder, repo git, atau image, pilih server,
lalu tekan **Deploy**. Di balik layar, Hantra memakai [Kamal 2](https://kamal-deploy.org),
tool zero-downtime yang sama yang dipakai Basecamp dan HEY, jadi tidak ada bagian setup
kamu yang terkunci ke Hantra. Kamu bisa berhenti pakai Hantra kapan saja dan tetap deploy
dengan Kamal biasa.

<details>
<summary><b>Baru pertama kali deploy? Istilahnya dalam dua menit</b></summary>

| Istilah | Artinya di sini |
| --- | --- |
| **Deploy** | Memasang versi baru aplikasimu supaya bisa dibuka di internet. |
| **Server / VPS** | Komputer yang kamu sewa secara online, mulai sekitar $5 sebulan, di Hetzner, DigitalOcean, Vultr, Contabo, IDCloudHost, dan lainnya. Aplikasimu jalan di sana, jadi kamu deploy aplikasi web ke VPS sendiri, bukan ke platform orang lain. |
| **SSH** | Jalur aman antara komputermu dan server. Hantra yang membuat dan menyimpan kuncinya. |
| **Docker image** | Aplikasimu yang sudah dibungkus bersama semua yang dibutuhkannya, jadi jalannya sama di mana pun. Hantra yang membuatnya untukmu. |
| **Kamal** | Tool open source (Hantra memakai Kamal 2) yang menjalankan versi baru, mengecek apakah versi itu sehat, lalu mengalihkan traffic tanpa downtime. |
| **Domain dan HTTPS** | Alamat aplikasimu, misalnya `shop.example.com`, lengkap dengan ikon gembok. Hantra memasang sertifikat gratis dari Let's Encrypt. |
| **Env variable dan rahasia** | Pengaturan yang dibaca aplikasimu saat mulai, misalnya alamat database atau API key. Rahasia (secret) adalah yang privat, dan selalu disimpan terenkripsi. |
| **Rollback** | Kembali ke versi sebelumnya dengan sekali klik kalau ada yang salah. |

</details>

## Fitur

<table>
<tr>
<td width="50%" valign="top">

**Deploy hampir apa saja**
Hantra mendeteksi stack yang kamu pakai dan menulis Dockerfile multi-stage dengan
versi yang dikunci: Next.js, Nuxt, SvelteKit, Remix, Astro, NestJS dan server Node
lain, Bun, Deno, situs statis (Vite, Angular, Gatsby, Docusaurus, HTML biasa),
Django, FastAPI, Flask, Go, Rust, Laravel dan PHP, Rails, Spring dan Java, .NET,
Phoenix. Sudah punya Dockerfile? Hantra pakai punyamu. Punya image publik? Deploy
saja apa adanya.

**Dicek sebelum rusak**
Sebelum setiap deploy, Hantra mengecek Docker di komputermu, mesin deploy, kode
kamu, koneksi SSH, Docker di server, port 80 dan 443, sisa disk, dan DNS. Kalau
ada yang salah, langsung ada tombol perbaikan atau perintah yang tinggal disalin.

**Server siap dalam semenit**
Ketik IP-nya. Hantra membuat kunci khusus untuk server itu, memasangnya dengan
password yang kamu ketik sekali (atau satu baris yang kamu tempel ke konsol
provider), lalu mengunci identitas server.

</td>
<td width="50%" valign="top">

**Env dan rahasia per proyek**
Edit variabel sebagai tabel, file `.env`, atau JSON. Rahasia disimpan di vault
terenkripsi, disamarkan di setiap log, dan sampai ke app kamu sebagai environment
variable di container.

**Git host apa saja**
GitHub, GitLab, Bitbucket, Azure DevOps, Gitea, Forgejo, atau server self-hosted
di kantor, termasuk port custom dan certificate authority privat. Token dan deploy
key tetap di vault, tidak pernah ditaruh di URL.

**Riwayat dan rollback**
Setiap run disimpan lengkap dengan log, pesan error yang mudah dibaca, dan saran
perbaikan. Rollback ke versi mana pun yang masih ada di server dengan sekali klik.

</td>
</tr>
</table>

<p align="center">
<img src="docs/assets/ready.png" alt="Pengecekan kesiapan dengan tombol perbaikan" width="49%" />
<img src="docs/assets/env.png" alt="Editor env dan rahasia" width="49%" />
</p>

## Instalasi

**macOS dan Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1 | iex
```

Skrip ini memilih build yang cocok untuk sistemmu, mencocokkannya dengan
`SHA256SUMS` dari rilis, lalu memasangnya. Tidak ada hal lain yang diunduh atau
dikirim.

Lebih suka klik? Setiap [rilis](https://github.com/Naqara-Dev/Hantra/releases/latest)
punya file berikut:

| Sistem | File | Terpasang di |
| --- | --- | --- |
| macOS 12 atau lebih baru, Apple silicon dan Intel | `Hantra-macos-universal.dmg` | `/Applications/Hantra.app` |
| Windows 10 dan 11 | `Hantra-windows-amd64-setup.exe` | `%LOCALAPPDATA%\Programs\Hantra` |
| Ubuntu 24.04+, Debian 13+ | `hantra-linux-amd64.deb`, `hantra-linux-arm64.deb` | `/usr/bin/hantra` |
| Fedora 40+ | `hantra-linux-amd64.rpm`, `hantra-linux-arm64.rpm` | `/usr/bin/hantra` |
| Linux lainnya | `Hantra-linux-amd64.AppImage`, `Hantra-linux-arm64.AppImage` | di mana saja kamu menyimpannya |

Installer Windows tidak butuh hak admin dan akan menambahkan Microsoft WebView2
kalau belum ada. Di Linux, skrip memakai `.deb` atau `.rpm` kalau sistemmu punya
WebKitGTK 6.0, dan AppImage kalau tidak.

<details>
<summary><b>"Unidentified developer" atau "Windows protected your PC"</b></summary>

Build yang belum ditandatangani memunculkan peringatan saat pertama kali dibuka
dari file hasil unduhan browser. Skrip instalasi tidak kena masalah ini.

- **macOS:** buka **System Settings, Privacy & Security** lalu klik
  **Open Anyway**, atau jalankan `xattr -dr com.apple.quarantine /Applications/Hantra.app`.
- **Windows:** klik **More info**, lalu **Run anyway**.

</details>

<details>
<summary><b>Instalasi headless untuk server dan home lab</b></summary>

Build headless adalah Hantra yang sama, hanya tanpa jendela. Tidak butuh GTK
atau WebView, dan kamu dapat `hantra serve` dan `hantra mcp`.

```sh
# macOS or Linux, installs /usr/local/bin/hantra
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh -s -- --server

# Linux, also runs `hantra serve` as a systemd service
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh -s -- --server --service
```

```powershell
# Windows, installs %LOCALAPPDATA%\Hantra\bin\hantra.exe and adds it to PATH
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1))) -Server
```

Arsip untuk Linux (amd64, arm64), macOS (arm64, amd64), dan Windows (amd64)
tersedia di setiap rilis sebagai `hantra-server-<os>-<arch>.tar.gz` atau `.zip`.

</details>

<details>
<summary><b>Pilih versi, update, uninstall</b></summary>

Kunci ke rilis tertentu dengan `sh -s -- --version v0.2.0` atau
`& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1))) -Version v0.2.0`.
Jalankan skripnya lagi untuk meng-update Hantra di tempat.

Hantra juga mengecek versi baru sendiri, dua kali sehari. Kalau ada,
**Update ke x.y.z** muncul di bagian bawah sidebar: baca apa yang berubah, lalu
update dan buka ulang, tunda, atau lewati versi itu. Hasil unduhan dicek dengan
`SHA256SUMS` rilis sebelum ada yang diganti, dan update tidak jalan selama ada
deploy. Instalasi `.deb` dan `.rpm` diupdate lewat skrip di atas, dan versi
headless dengan `hantra update`. Pengecekan bisa dimatikan di
**Pengaturan, Pembaruan**.

| Sistem | Uninstall | Data kamu |
| --- | --- | --- |
| macOS | Seret `Hantra.app` ke Trash | `~/Library/Application Support/Hantra` |
| Windows | Settings, Apps, Hantra, Uninstall | `%APPDATA%\Hantra` |
| Linux | `sudo apt remove hantra` atau `sudo dnf remove hantra`, atau hapus file AppImage-nya | `~/.config/hantra` |

Uninstall tidak menghapus folder data, jadi kalau Hantra dipasang lagi, kamu
bisa lanjut dari posisi terakhir. Item vault yang tersimpan di keychain sistem
tetap ada sampai kamu menghapusnya.

</details>

## Portal web

Hantra adalah aplikasi desktop, tapi juga bisa dibuka lewat browser. Nyalakan
**Pengaturan, Portal web** lalu cek deploy dari HP, atau jalankan Hantra di
mesin yang selalu menyala dengan `hantra serve` dan pakai dari komputer mana saja.

<table>
<tr>
<td width="300" valign="top"><img src="docs/assets/portal.gif" alt="Masuk ke portal web Hantra dari HP lalu deploy" width="280" /></td>
<td valign="top">

**Aplikasi yang sama, di browser.** Proyek, server, env, riwayat, log, dan
deploy semuanya bisa. Tampilannya sama persis, disajikan langsung oleh Hantra.

**Tiga cara membukanya**

| Kamu mau | Caranya |
| --- | --- |
| Hanya dari komputer ini | **Komputer ini**, lalu buka `http://localhost:7420` |
| Dari HP di rumah atau kantor | **Jaringan dan VPN**, lalu buka alamat yang muncul di Pengaturan |
| Dari mana saja | Pasang [Tailscale](https://tailscale.com) di kedua perangkat lalu pakai **Jaringan dan VPN**, atau taruh Hantra di belakang tunnel |

**Terkunci secara bawaan.** Password pilihanmu (disimpan sebagai hash Argon2id),
sesi yang bisa kedaluwarsa, percobaan password yang diperlambat dan dibatasi,
HTTPS di jaringan, header browser yang ketat, dan daftar perangkat yang sedang
masuk yang bisa kamu keluarkan sekaligus. Nilai rahasia, file kunci, dan
pengaturan portal itu sendiri tetap di komputer yang menjalankan Hantra.

[Panduan lengkap](docs/id/portal.md)

</td>
</tr>
</table>

Jalankan tanpa jendela di server rumahan atau mesin yang sedang nganggur:

```sh
hantra password          # choose the portal password
hantra serve -network    # https://<this machine>:7420 for your network and Tailscale
```

## Lihat langsung

<p align="center">
<img src="docs/assets/env.gif" alt="Menambah rahasia dan mengganti editor antara tabel, .env, dan JSON" width="860" />
</p>
<p align="center"><sub>Env dan rahasia: kunci sebuah variabel untuk menjadikannya rahasia, atau edit semuanya sebagai <code>.env</code> atau JSON.</sub></p>

## Cara kerja

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/how-it-works-dark.svg" />
  <img src="docs/assets/how-it-works-light.svg" alt="Komputermu membuat image, menjalankan Kamal, dan menyajikan registry privat. Image dikirim lewat tunnel SSH ke Docker di server, lalu kamal-proxy mengalihkan traffic ke versi baru setelah health check lolos." width="920" />
</picture>

1. Image di-build di mesinmu, jadi server tidak butuh build tools dan tidak
   perlu akses ke kodemu.
2. Image dikirim ke server lewat tunnel SSH. Tidak ada registry eksternal dan
   tidak perlu bikin akun apa pun.
3. Kamal menjalankan versi baru di samping versi lama, menunggu health check
   lolos, baru setelah itu mengalihkan traffic. kamal-proxy mengurus HTTPS
   dengan Let's Encrypt.

Tidak ada bagian Hantra yang jalan di server. Isinya hanya Docker, kamal-proxy,
dan app kamu.

## Keamanan

- **Vault terenkripsi.** Kunci server, token git, dan rahasia app dienkripsi
  dengan AES-256-GCM, dan setiap item terikat ke pemiliknya. Kunci vault
  disimpan di keychain sistem, atau diturunkan dari passphrase kamu dengan
  Argon2id. Database lokal hanya menyimpan ciphertext dan referensi.
- **Rahasia tetap rahasia.** Nilainya tidak pernah ditulis ke disk sebagai teks
  biasa, tidak ditampilkan lagi setelah disimpan kecuali kamu minta, dan
  disamarkan jadi `••••` di setiap log yang ditampilkan atau disimpan Hantra.
- **Identitas server dikunci.** Host key setiap server dicatat dan dikunci saat
  pertama kali terhubung. Kalau suatu saat berubah, Hantra berhenti dan bertanya.
- **Input divalidasi.** Setiap nilai dari UI dicek dulu sebelum sampai ke SSH,
  git, Docker, atau Kamal.
- **Portal web yang hati-hati.** Mati secara bawaan. Kalau dinyalakan, portal
  butuh password, membatasi percobaan, memakai HTTPS di luar komputer ini, dan
  menolak permintaan dari situs lain dan nama host yang tidak dikenal. Nilai
  rahasia tidak pernah ditampilkan di portal, dan portal tidak bisa membaca
  folder, mengganti server atau image sebuah proyek, atau mengubah vault.
- **Proyek tidak bisa menjalankan kode di komputermu.** Hantra memberi Kamal
  folder hooks dan secrets miliknya sendiri, jadi skrip di folder `.kamal`
  sebuah repo tidak pernah dijalankan. Config hanya ditulis ke file asli di
  dalam proyek, tidak pernah lewat link.
- **Server kamu tetap milikmu.** Sebelum deploy pertama, Hantra mengecek bahwa
  tidak ada app lain di server yang memakai nama yang sama dan tidak ada yang
  memakai port 80 dan 443. Hantra hanya menambah dan menghapus baris SSH key
  miliknya sendiri, dan tidak pernah meninggalkan `authorized_keys` setengah
  jadi. Menghapus app hanya menghapus app itu; kamal-proxy dan app lain tetap
  jalan. Kalau namanya sudah dipakai, Hantra bertanya dulu sebelum
  menggantinya. Config web server dan app lain tidak disentuh.
- **Komputermu juga tetap milikmu.** Kalau setup Kamal lain sudah menjalankan
  registry lokal, Hantra memakainya apa adanya, tidak menggantinya. Kalau
  belum ada, Hantra memilih port yang kosong dan tidak pernah 5000 atau 7000,
  yang dipakai AirPlay di macOS.
- **Tanpa telemetri.** Hantra hanya berkomunikasi dengan Docker, server kamu,
  git host kamu, registry yang menyajikan image dengan versi yang dikunci, dan
  GitHub untuk mengecek versi baru. Selain itu tidak ada, dan tidak ada data
  tentang kamu atau proyekmu yang dikirim. Pengecekan versi bisa dimatikan di
  Pengaturan.

## Asisten AI

Hantra mendukung [Model Context Protocol](https://modelcontextprotocol.io), jadi
Claude Code, Claude Desktop, Cursor, VS Code, Windsurf, Codex, dan klien MCP lain
bisa mengecek kesiapan, membaca log run, dan, kalau kamu izinkan, melakukan
deploy, rollback, atau restart proyekmu.

- Mati secara bawaan. Pilih **Lihat saja** atau **Boleh deploy** di
  **Pengaturan, Akses asisten AI**.
- Dengan **Boleh deploy**, setiap perubahan menunggu klik kamu di Hantra, kecuali
  kamu mematikan opsi itu.
- Nilai rahasia, kunci, dan token tidak pernah bisa diakses asisten.

Klien menjalankan `hantra mcp`. Pakai path sesuai sistemmu:

| Sistem | Perintah |
| --- | --- |
| macOS | `/Applications/Hantra.app/Contents/MacOS/hantra` |
| Windows | `%LOCALAPPDATA%\Programs\Hantra\hantra.exe` |
| Linux (.deb, .rpm) | `/usr/bin/hantra` |
| Linux (AppImage lewat skrip) | `~/.local/share/hantra/Hantra.AppImage` |
| Headless | `/usr/local/bin/hantra`, atau `%LOCALAPPDATA%\Hantra\bin\hantra.exe` di Windows |

Contohnya, dengan Claude Code:

```sh
# macOS
claude mcp add hantra -- /Applications/Hantra.app/Contents/MacOS/hantra mcp

# Linux
claude mcp add hantra -- /usr/bin/hantra mcp
```

```powershell
# Windows
claude mcp add hantra -- "$env:LOCALAPPDATA\Programs\Hantra\hantra.exe" mcp
```

Pengaturan menampilkan perintah yang pas untuk instalasimu.
[docs/id/asisten.md](docs/id/asisten.md) berisi setup siap tempel untuk semua
klien di atas dan daftar lengkap tool-nya.

## Kebutuhan sistem

- macOS 12 atau lebih baru, Windows 10 atau 11, atau desktop Linux (`.deb` dan
  `.rpm` butuh WebKitGTK 6.0, AppImage jalan hampir di mana saja)
- Docker Desktop, OrbStack, Colima, atau Docker Engine di komputermu
- Server yang bisa kamu akses lewat SSH (disarankan Ubuntu atau Debian)

Hantra tersedia dalam bahasa Inggris dan Bahasa Indonesia.

## Pengembangan

Hantra dibuat dengan [Wails 3](https://v3.wails.io), Go, dan Svelte 5.

```sh
# once
cd frontend && npm ci && cd ..

# desktop app with hot reload
wails3 dev

# the UI alone, in a browser, against a fake backend
cd frontend && npm run dev:mock
#   ?fresh            start at onboarding
#   ?fail             make deploys fail
#   ?notready         show failing readiness checks
#   ?mcp              simulate an assistant asking to deploy
#   ?theme=light      force the light theme
#   ?route=project&id=p1&tab=env   open a screen directly
#   ?portal           the browser version, with its sign-in (password: correct horse)

# the browser version against a running `hantra serve`
cd frontend && npm run dev:portal

# checks
go test ./internal/...
go vet ./...
cd frontend && npm run check && npm run check:i18n && npm test

# end to end: Kamal sungguhan ke server sementara di Docker
# (HANTRA_E2E_HOST adalah alamat komputer ini yang juga bisa dijangkau Docker)
docker build -t hantra-e2e-vps:1 internal/e2e/vps
HANTRA_E2E_HOST=192.168.1.10 go test -tags e2e -v -timeout 60m ./internal/e2e

# release build for this machine
wails3 build

# installers
wails3 task darwin:package:dmg:universal VERSION=0.2.0   # bin/Hantra.dmg
wails3 task windows:package VERSION=0.2.0                # bin/hantra-amd64-installer.exe
wails3 task linux:package VERSION=0.2.0                  # bin/*.deb, *.rpm, *.AppImage

# headless CLI, no cgo
CGO_ENABLED=0 go build -tags server,production -o bin/hantra-server .
```

Push tag seperti `v0.2.0` akan menjalankan `.github/workflows/release.yml`, yang
membuat semua installer di atas plus arsip headless, menulis `SHA256SUMS`, dan
memublikasikan rilis di GitHub. Signing dan notarization aktif kalau secret yang
tercantum di bagian atas file itu sudah ada.

Teks UI ada di `frontend/scripts/messages.py`, yang menghasilkan
`frontend/messages/en.json` dan `id.json`. `npm run check:i18n` gagal kalau ada
key yang hilang, teks literal di komponen, atau em dash dan en dash.

Set `HANTRA_DATA_DIR` supaya database development terpisah dari database aslimu.

<details>
<summary><b>Struktur proyek</b></summary>

```
main.go, cli.go         window, `hantra serve`, `hantra password`, `hantra mcp`
internal/portal         web portal: sign in, sessions, calls, events, TLS
internal/app            thin Wails services, error marshalling
internal/core           use cases: servers, projects, deploys, readiness, vault view
internal/mcp            Model Context Protocol server and stdio bridge
internal/vault          encrypted item store
internal/validate       input validation shared by every use case
internal/redact         secret masking for logs
internal/sshx           keys, pinned host keys, server probe
internal/kamal          config rendering, ownership checks, log patterns
internal/templates      Dockerfile, deploy.yml and secrets templates
internal/detect         framework detection
internal/source         git sync, host keys, version naming
internal/dockerx        Docker CLI wrapper
internal/store          SQLite and migrations
internal/apperr         error codes returned to the UI
frontend/               Svelte 5 UI
docs/adr                architecture decisions
```

</details>

<details>
<summary><b>Versi yang dikunci</b></summary>

| Apa | Versi |
| --- | --- |
| Wails | 3.1.0 |
| Go | 1.26.0 |
| Image Kamal | `ghcr.io/basecamp/kamal:v2.12.0` |
| Image build Node | `node:26.14.0-alpine3.23` |
| Image runtime statis | `nginxinc/nginx-unprivileged:1.30.6-alpine` |
| corepack / bun saat build | 0.37.0 / 1.4.5 |
| Bun / Deno | `oven/bun:1.4.5-alpine` / `denoland/deno:2.9.9` |
| Python (uv / poetry / pipenv) | `python:3.14.11-slim-trixie` (0.13.17 / 2.5.3 / 2026.14.1) |
| Go / Rust | `golang:1.27.5-alpine3.25` / `rust:1.100.1-slim-trixie` |
| PHP / Composer | `dunglas/frankenphp:1.14.1-php8.4.28-trixie` / `composer:2.11.4` |
| Ruby | `ruby:3.4.13-slim-trixie` |
| Java (Maven / Gradle) | `eclipse-temurin:21.0.13_9` jdk dan jre, `maven:3.9.16-eclipse-temurin-21` / `gradle:8.14.9-jdk21-noble` |
| .NET 8 / 9 / 10 | SDK 8.0.428 / 9.0.321 / 10.0.405, ASP.NET 8.0.34 / 9.0.23 / 10.0.16 |
| Elixir | `hexpm/elixir:1.19.7-erlang-28.5.0.10-debian-trixie-20261123-slim` |
| Base runtime | `alpine:3.25.1`, `debian:trixie-20261123-slim` |
| Svelte / Vite / TypeScript | 5.61.1 / 8.4.4 / 5.9.3 |
| Geist / Geist Mono | 5.3.1 / 5.3.1 |
| Driver SQLite | modernc.org/sqlite 1.64.0 |
| go-git / go-keyring / x/crypto | 5.19.5 / 0.2.9 / 0.62.0 |

</details>

## Status

Hantra masih rilis awal (v0.1). Alur utamanya, dari menambah server sampai
deploy, rollback, dan membaca log, sudah jalan dari awal sampai akhir. Pasti
masih ada yang belum mulus, jadi silakan buka issue kalau kamu menemukannya.

## Lisensi

[MIT](LICENSE). Bebas dipakai, diubah, dan dirilis.

---

<div align="center">
Dibuat oleh <a href="https://naqara.dev">Naqara Dev</a>
</div>
