# Asisten AI (MCP)

Hantra punya server [Model Context Protocol](https://modelcontextprotocol.io)
(MCP), jadi asisten AI seperti Claude Code dan Cursor bisa melihat proyekmu dan,
kalau kamu izinkan, men-deploy-nya.

MCP adalah standar terbuka yang membuat asisten AI bisa memakai aplikasi lain
dengan aman. Kamu cukup bilang "deploy Coffee Shop ke production" di chat, dan
asisten memanggil Hantra untuk melakukannya.

## Menyalakan

Buka **Pengaturan, Akses asisten AI** lalu pilih levelnya:

| Level | Yang bisa dilakukan asisten |
| --- | --- |
| Mati (bawaan) | Tidak ada. Hantra tidak mendengarkan. |
| Lihat saja | Melihat daftar proyek, server, dan riwayat, mengecek kesiapan, membaca log, mengetes koneksi server. |
| Boleh deploy | Semua di atas, ditambah deploy, rollback, dan restart. |

Di level **Boleh deploy**, opsi **Tanya saya dulu sebelum deploy, rollback, atau
restart** menyala secara bawaan. Hantra akan menampilkan dialog berisi nama
asisten dan proyeknya, dan aksi baru berjalan setelah kamu menekan **Izinkan**.
Permintaan yang tidak dijawab dibatalkan setelah dua menit.

Di mesin tanpa jendela (headless), atur levelnya lewat command line, lalu
jalankan atau restart `hantra serve`:

```sh
hantra assistants read      # atau: deploy, off
```

Dialog persetujuan akan muncul di portal web.

## Hubungkan asisten

Asisten menjalankan `hantra mcp`, jembatan kecil yang meneruskan permintaan ke
Hantra lewat socket di folder data, yang hanya bisa dibuka oleh user kamu. Kalau
aplikasi desktop sedang tertutup, jembatan ini membukanya di latar belakang.
Untuk versi headless, biarkan `hantra serve` tetap berjalan.

**Pengaturan, Akses asisten AI** menampilkan perintah yang pas untuk instalasimu.
Ini lokasi yang biasa dipakai:

| Dipasang lewat | File yang dijalankan |
| --- | --- |
| Aplikasi macOS | `/Applications/Hantra.app/Contents/MacOS/hantra` |
| Installer Windows | `C:\Users\<you>\AppData\Local\Programs\Hantra\hantra.exe` |
| Linux `.deb` atau `.rpm` | `/usr/bin/hantra` |
| Linux AppImage (lewat skrip install) | `/home/<you>/.local/share/hantra/Hantra.AppImage` |
| Headless di macOS atau Linux | `/usr/local/bin/hantra` |
| Headless di Windows | `C:\Users\<you>\AppData\Local\Hantra\bin\hantra.exe` |

Pakai path lengkap. Kebanyakan asisten tidak mengenali `~` atau
`%LOCALAPPDATA%`, dan di JSON setiap backslash harus ditulis dua kali. Contoh di
bawah memakai path macOS, ganti dengan milikmu.

### Claude Code

```sh
# macOS
claude mcp add --scope user hantra -- /Applications/Hantra.app/Contents/MacOS/hantra mcp

# Linux
claude mcp add --scope user hantra -- /usr/bin/hantra mcp
```

```powershell
# Windows
claude mcp add --scope user hantra -- "$env:LOCALAPPDATA\Programs\Hantra\hantra.exe" mcp
```

Hapus `--scope user` kalau Hantra hanya mau dipasang di proyek yang sedang dibuka.

### Claude Desktop

Buka **Settings, Developer, Edit Config**, atau ubah file-nya langsung:

- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

```json
{
  "mcpServers": {
    "hantra": {
      "command": "/Applications/Hantra.app/Contents/MacOS/hantra",
      "args": ["mcp"]
    }
  }
}
```

Di Windows:

```json
{
  "mcpServers": {
    "hantra": {
      "command": "C:\\Users\\<you>\\AppData\\Local\\Programs\\Hantra\\hantra.exe",
      "args": ["mcp"]
    }
  }
}
```

Setelah itu, buka ulang Claude Desktop.

### Cursor

Tambahkan ini ke `~/.cursor/mcp.json` untuk semua proyek (di Windows
`%USERPROFILE%\.cursor\mcp.json`), atau ke `.cursor/mcp.json` untuk satu proyek:

```json
{
  "mcpServers": {
    "hantra": {
      "command": "/Applications/Hantra.app/Contents/MacOS/hantra",
      "args": ["mcp"]
    }
  }
}
```

### VS Code

```sh
# macOS
code --add-mcp '{"name":"hantra","type":"stdio","command":"/Applications/Hantra.app/Contents/MacOS/hantra","args":["mcp"]}'

# Linux
code --add-mcp '{"name":"hantra","type":"stdio","command":"/usr/bin/hantra","args":["mcp"]}'
```

Di Windows, jalankan **MCP: Add Server** dari Command Palette, pilih
**Command (stdio)**, lalu isi
`C:\Users\<you>\AppData\Local\Programs\Hantra\hantra.exe mcp`.

Atau taruh di `.vscode/mcp.json` untuk satu workspace:

```json
{
  "servers": {
    "hantra": {
      "type": "stdio",
      "command": "/Applications/Hantra.app/Contents/MacOS/hantra",
      "args": ["mcp"]
    }
  }
}
```

### Windsurf

Ubah `~/.codeium/windsurf/mcp_config.json` (di Windows
`%USERPROFILE%\.codeium\windsurf\mcp_config.json`):

```json
{
  "mcpServers": {
    "hantra": {
      "command": "/Applications/Hantra.app/Contents/MacOS/hantra",
      "args": ["mcp"]
    }
  }
}
```

### Codex CLI

```sh
# macOS
codex mcp add hantra -- /Applications/Hantra.app/Contents/MacOS/hantra mcp

# Linux
codex mcp add hantra -- /usr/bin/hantra mcp
```

```powershell
# Windows
codex mcp add hantra -- "$env:LOCALAPPDATA\Programs\Hantra\hantra.exe" mcp
```

Atau tambahkan sendiri ke `~/.codex/config.toml`:

```toml
[mcp_servers.hantra]
command = "/Applications/Hantra.app/Contents/MacOS/hantra"
args = ["mcp"]
```

### Asisten lain

Hantra adalah server stdio standar. Kebanyakan asisten menerima bentuk ini:

```json
{
  "mcpServers": {
    "hantra": {
      "command": "/path/to/hantra",
      "args": ["mcp"]
    }
  }
}
```

### Cek koneksinya

Minta asisten untuk "tampilkan proyek Hantra saya". Kalau jawabannya Hantra
tidak berjalan atau aksesnya mati, buka Hantra lalu pilih **Lihat saja** atau
**Boleh deploy** di **Pengaturan, Akses asisten AI**.

## Tools

| Tool | Level | Fungsi |
| --- | --- | --- |
| `list_projects` | read | Proyek beserta server, alamat, versi aktif, dan deploy terakhir |
| `get_project` | read | Satu proyek, termasuk nama variabel env (tidak pernah nilainya) |
| `list_servers` | read | Server beserta OS, Docker, disk, dan jumlah aplikasi |
| `check_server` | read | Terhubung lewat SSH dengan kunci yang tersimpan dan memperbarui info |
| `check_ready` | read | Semua yang dibutuhkan deploy, beserta yang perlu diperbaiki |
| `list_runs` | read | Riwayat terbaru, dari yang paling baru |
| `get_run` | read | Status, tahapan, dan error sebuah run |
| `get_run_log` | read | Bagian akhir log, rahasia sudah disamarkan |
| `deploy` | deploy | Membangun dan mengirim proyek, mengembalikan id run |
| `rollback` | deploy | Kembali ke versi sebelumnya |
| `restart` | deploy | Me-restart container yang berjalan |

## Yang tidak pernah didapat asisten

Nilai rahasia, private key SSH, token git, passphrase vault, dan cara apa pun
untuk menambah server, mengubah rahasia, atau menghapus sesuatu. Semua itu tetap
di aplikasi, di tanganmu sendiri.

## Protokol

Hantra mendukung revisi stateless 2026-07-28 (`server/discover` dan `_meta` per
permintaan) serta handshake `initialize` versi sebelumnya (2025-11-25,
2025-06-18, 2025-03-26) lewat stdio.
