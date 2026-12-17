<div align="center">

<img src="build/appicon.png" width="96" alt="Hantra" />

# Hantra

**Build locally. Deliver anywhere.**

A small desktop app that ships your web apps to your own server.
No terminal, no YAML, no registry, no monthly platform bill.

[Install](#install) &nbsp;|&nbsp; [Features](#features) &nbsp;|&nbsp; [Web portal](#web-portal) &nbsp;|&nbsp; [How it works](#how-it-works) &nbsp;|&nbsp; [Security](#security) &nbsp;|&nbsp; [AI assistants](#ai-assistants) &nbsp;|&nbsp; [Development](#development)

**English** &nbsp;|&nbsp; [Bahasa Indonesia](README.id.md)

<img src="docs/assets/deploy.gif" alt="Deploying a Next.js project with Hantra: build, send, start, health check, done" width="860" />

</div>

## Why

Platforms make deploying easy and then charge for every app, seat and gigabyte.
A $5 VPS can run a dozen apps, but getting there means Dockerfiles, SSH keys,
registries, reverse proxies, TLS and a lot of YAML.

Hantra does that part for you. Pick a folder, a git repository or an image, pick a server,
press **Deploy**. Under the hood it uses [Kamal 2](https://kamal-deploy.org),
the same zero-downtime tool behind Basecamp and HEY, so nothing about your
setup is proprietary. You can walk away from Hantra any day and keep deploying
with plain Kamal.

<details>
<summary><b>New to deploying? The words in two minutes</b></summary>

| Word | What it means here |
| --- | --- |
| **Deploy** | Putting a new version of your app on the internet. |
| **Server / VPS** | A computer you rent online, from about $5 a month, at Hetzner, DigitalOcean, Vultr, Contabo, IDCloudHost and others. Your apps run there. |
| **SSH** | The secure line between your computer and the server. Hantra creates and stores the key for it. |
| **Docker image** | Your app packed with everything it needs, so it runs the same everywhere. Hantra builds it for you. |
| **Kamal** | The open source tool that starts the new version, checks it is healthy and switches traffic without downtime. |
| **Domain and HTTPS** | Your address, like `shop.example.com`, with the lock icon. Hantra sets up free certificates from Let's Encrypt. |
| **Env variables and secrets** | Settings your app reads at start, like a database address or an API key. Secrets are the private ones and stay encrypted. |
| **Rollback** | Going back to the previous version in one click when something is wrong. |

</details>

## Features

<table>
<tr>
<td width="50%" valign="top">

**Deploy almost anything**
Hantra detects the stack and writes a multi-stage Dockerfile with pinned
versions: Next.js, Nuxt, SvelteKit, Remix, Astro, NestJS and other Node
servers, Bun, Deno, static sites (Vite, Angular, Gatsby, Docusaurus, plain
HTML), Django, FastAPI, Flask, Go, Rust, Laravel and PHP, Rails, Spring and
Java, .NET, Phoenix. Have a Dockerfile? Hantra uses yours. Have a public
image? Deploy it as is.

**Checks before it breaks**
Before every deploy Hantra checks Docker on your computer, the deploy engine,
your code, the SSH connection, Docker on the server, ports 80 and 443, disk
space and DNS. Anything wrong comes with a fix button or a command to copy.

**Servers in a minute**
Type an IP. Hantra creates a key for that server, installs it with the password
you type once (or a line you paste into your provider's console) and pins the
server's identity.

</td>
<td width="50%" valign="top">

**Env and secrets per project**
Edit variables as a table, as a `.env` file or as JSON. Secrets live in an
encrypted vault, are masked in every log, and reach your app as container
environment variables.

**Any git host**
GitHub, GitLab, Bitbucket, Azure DevOps, Gitea, Forgejo, or the self-hosted
server at work, including custom ports and private certificate authorities.
Tokens and deploy keys stay in the vault, never in a URL.

**History and rollback**
Every run is kept with its log, a readable error and a suggested fix. Roll back
to any version that is still on the server in one click.

</td>
</tr>
</table>

<p align="center">
<img src="docs/assets/ready.png" alt="Readiness checks with fixes" width="49%" />
<img src="docs/assets/env.png" alt="Env and secrets editor" width="49%" />
</p>

## Install

**macOS and Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1 | iex
```

The script picks the right build for your system, checks it against the
release's `SHA256SUMS` and installs it. Nothing else is downloaded or sent.

Prefer to click? Every [release](https://github.com/Naqara-Dev/Hantra/releases/latest)
has these files:

| System | File | Installs to |
| --- | --- | --- |
| macOS 12 or later, Apple silicon and Intel | `Hantra-macos-universal.dmg` | `/Applications/Hantra.app` |
| Windows 10 and 11 | `Hantra-windows-amd64-setup.exe` | `%LOCALAPPDATA%\Programs\Hantra` |
| Ubuntu 24.04+, Debian 13+ | `hantra-linux-amd64.deb`, `hantra-linux-arm64.deb` | `/usr/bin/hantra` |
| Fedora 40+ | `hantra-linux-amd64.rpm`, `hantra-linux-arm64.rpm` | `/usr/bin/hantra` |
| Any other Linux | `Hantra-linux-amd64.AppImage`, `Hantra-linux-arm64.AppImage` | wherever you keep it |

The Windows installer needs no admin rights and adds Microsoft WebView2 if it is
missing. On Linux the script uses the `.deb` or `.rpm` when your system has
WebKitGTK 6.0 and the AppImage otherwise.

<details>
<summary><b>"Unidentified developer" or "Windows protected your PC"</b></summary>

Builds that are not signed yet trigger a warning the first time you open them
from a browser download. The install scripts avoid it.

- **macOS:** open **System Settings, Privacy & Security** and click
  **Open Anyway**, or run `xattr -dr com.apple.quarantine /Applications/Hantra.app`.
- **Windows:** click **More info**, then **Run anyway**.

</details>

<details>
<summary><b>Headless install for servers and home labs</b></summary>

The headless build is the same Hantra without a window. It needs no GTK or
WebView and gives you `hantra serve` and `hantra mcp`.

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

Archives for Linux (amd64, arm64), macOS (arm64, amd64) and Windows (amd64) are
on every release as `hantra-server-<os>-<arch>.tar.gz` or `.zip`.

</details>

<details>
<summary><b>Pick a version, update, uninstall</b></summary>

Pin a release with `sh -s -- --version v0.2.0` or
`& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.ps1))) -Version v0.2.0`.
Running the script again updates Hantra in place.

Hantra also looks for new versions by itself, twice a day. When one is out,
**Update to x.y.z** shows at the bottom of the sidebar: read what changed, then
update and restart, wait, or skip that version. The download is checked against
the release's `SHA256SUMS` before anything is replaced, and nothing runs while a
deploy is in progress. The `.deb` and `.rpm` installs update through the script
above, and the headless build with `hantra update`. Turn the check off in
**Settings, Updates**.

| System | Uninstall | Your data |
| --- | --- | --- |
| macOS | Drag `Hantra.app` to the Trash | `~/Library/Application Support/Hantra` |
| Windows | Settings, Apps, Hantra, Uninstall | `%APPDATA%\Hantra` |
| Linux | `sudo apt remove hantra` or `sudo dnf remove hantra`, or delete the AppImage | `~/.config/hantra` |

Uninstalling keeps your data folder, so a reinstall picks up where you left off.
Vault items stored in the system keychain stay there until you delete them.

</details>

## Web portal

Hantra is a desktop app, and it can also open itself to your browser. Turn on
**Settings, Web portal** and check a deploy from your phone, or run Hantra on
an always-on machine with `hantra serve` and use it from any computer.

<table>
<tr>
<td width="300" valign="top"><img src="docs/assets/portal.gif" alt="Signing in to the Hantra web portal on a phone and deploying" width="280" /></td>
<td valign="top">

**Same app, in a browser.** Projects, servers, env, history, logs and
deploys all work. It is the same interface, served by Hantra itself.

**Three ways to reach it**

| You want | Do this |
| --- | --- |
| Only this computer | **This computer**, then open `http://localhost:7420` |
| Your phone at home or the office | **Network and VPN**, then open the address Settings shows |
| Anywhere | Install [Tailscale](https://tailscale.com) on both devices and use **Network and VPN**, or put Hantra behind a tunnel |

**Locked down by default.** A password you choose (stored as an Argon2id
hash), sessions that expire, slow and limited password tries, HTTPS on the
network, strict browser headers and a list of signed-in devices you can sign
out at once. Secret values, key files and the portal's own settings stay on
the computer that runs Hantra.

[Full guide](docs/en/portal.md)

</td>
</tr>
</table>

Run it without a window on a home server or a spare machine:

```sh
hantra password          # choose the portal password
hantra serve -network    # https://<this machine>:7420 for your network and Tailscale
```

## See it work

<p align="center">
<img src="docs/assets/env.gif" alt="Adding a secret and switching the editor between table, .env and JSON" width="860" />
</p>
<p align="center"><sub>Env and secrets: lock a variable to make it a secret, or edit everything as <code>.env</code> or JSON.</sub></p>

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/how-it-works-dark.svg" />
  <img src="docs/assets/how-it-works-light.svg" alt="Your computer builds the image, runs Kamal and serves a private registry. The image goes through an SSH tunnel to Docker on your server, where kamal-proxy switches traffic to the new version after the health check." width="920" />
</picture>

1. The image is built on your machine, so the server needs no build tools and
   no access to your code.
2. It travels to the server through an SSH tunnel. There is no external
   registry and no account to create.
3. Kamal starts the new version next to the old one, waits for the health check
   and only then switches traffic. kamal-proxy handles HTTPS with Let's Encrypt.

Nothing of Hantra runs on the server. It is Docker, kamal-proxy and your apps.

## Security

- **Encrypted vault.** Server keys, git tokens and app secrets are encrypted
  with AES-256-GCM, each item bound to its owner. The vault key lives in the
  system keychain, or is derived from your passphrase with Argon2id. The local
  database stores only ciphertext and references.
- **Secrets stay secret.** Values are never written to disk in plain text,
  never shown again after saving unless you ask, and masked as `••••` in every
  log Hantra shows or stores.
- **Pinned servers.** Each server's host key is pinned on first contact.
  If it ever changes, Hantra stops and asks.
- **Validated input.** Every value from the UI is checked before it reaches
  SSH, git, Docker or Kamal.
- **A careful web portal.** Off by default. When on, it needs a password,
  limits tries, uses HTTPS off this computer and refuses requests from other
  websites and unknown host names. Secret values are never shown in the
  portal, and it can't read folders, swap a project's server or image, or
  change the vault.
- **Projects can't run code on your computer.** Hantra gives Kamal its own
  hooks and secrets folders, so scripts in a repo's `.kamal` folder never run.
  Config is only written to real files inside the project, never through a
  link.
- **Your server stays yours.** Before the first deploy Hantra checks that no
  other app on the server uses the same name and that nothing else holds ports
  80 and 443. It adds and removes only its own SSH key line and never leaves
  `authorized_keys` half written. Removing an app removes that app only;
  kamal-proxy and your other apps keep running. If the same name is already
  taken, Hantra asks before replacing it. It doesn't touch your web server
  config or other apps.
- **Your computer stays yours too.** If another Kamal setup already runs a
  local registry, Hantra uses it as is instead of replacing it. Otherwise it
  picks a free port and never 5000 or 7000, which macOS gives to AirPlay.
- **No telemetry.** Hantra talks to Docker, your servers, your git host, the
  registries that serve its pinned images and GitHub, to look for new versions.
  Nothing else, and no data about you or your projects. The version check can
  be turned off in Settings.

## AI assistants

Hantra speaks the [Model Context Protocol](https://modelcontextprotocol.io), so
Claude Code, Claude Desktop, Cursor, VS Code, Windsurf, Codex and other MCP
clients can check readiness, read run logs and, if you allow it, deploy, roll
back or restart your projects.

- Off by default. Choose **Read only** or **Can deploy** in **Settings, AI
  assistant access**.
- With **Can deploy**, every change waits for your click in Hantra unless you
  turn that off.
- Secret values, keys and tokens are never available to assistants.

Clients start `hantra mcp`. Use the path for your system:

| System | Command |
| --- | --- |
| macOS | `/Applications/Hantra.app/Contents/MacOS/hantra` |
| Windows | `%LOCALAPPDATA%\Programs\Hantra\hantra.exe` |
| Linux (.deb, .rpm) | `/usr/bin/hantra` |
| Linux (AppImage via the script) | `~/.local/share/hantra/Hantra.AppImage` |
| Headless | `/usr/local/bin/hantra`, or `%LOCALAPPDATA%\Hantra\bin\hantra.exe` on Windows |

For example, with Claude Code:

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

Settings shows the exact command for your installation.
[docs/en/assistants.md](docs/en/assistants.md) has ready to paste setups for
every client above and the full tool list.

## Requirements

- macOS 12 or later, Windows 10 or 11, or a Linux desktop (the `.deb` and `.rpm`
  need WebKitGTK 6.0, the AppImage runs almost anywhere)
- Docker Desktop, OrbStack, Colima or Docker Engine on your computer
- A server you can reach over SSH (Ubuntu or Debian recommended)

Hantra is available in English and Bahasa Indonesia.

## Development

Hantra is built with [Wails 3](https://v3.wails.io), Go and Svelte 5.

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

# end to end: real Kamal against throwaway servers in Docker
# (HANTRA_E2E_HOST is an address of this machine that Docker can reach too)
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

Pushing a tag like `v0.2.0` runs `.github/workflows/release.yml`, which builds
every installer above plus the headless archives, writes `SHA256SUMS` and
publishes the GitHub release. Signing and notarization switch on when the
secrets listed at the top of that file exist.

UI text lives in `frontend/scripts/messages.py`, which writes
`frontend/messages/en.json` and `id.json`. `npm run check:i18n` fails on
missing keys, literal text in components and em or en dashes.

Set `HANTRA_DATA_DIR` to keep a development database away from your real one.

<details>
<summary><b>Project layout</b></summary>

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
<summary><b>Pinned versions</b></summary>

| What | Version |
| --- | --- |
| Wails | 3.1.0 |
| Go | 1.26.0 |
| Kamal image | `ghcr.io/basecamp/kamal:v2.12.0` |
| Node build image | `node:26.14.0-alpine3.23` |
| Static runtime image | `nginxinc/nginx-unprivileged:1.30.6-alpine` |
| corepack / bun in builds | 0.37.0 / 1.4.5 |
| Bun / Deno | `oven/bun:1.4.5-alpine` / `denoland/deno:2.9.9` |
| Python (uv / poetry / pipenv) | `python:3.14.11-slim-trixie` (0.13.17 / 2.5.3 / 2026.14.1) |
| Go / Rust | `golang:1.27.5-alpine3.25` / `rust:1.100.1-slim-trixie` |
| PHP / Composer | `dunglas/frankenphp:1.14.1-php8.4.28-trixie` / `composer:2.11.4` |
| Ruby | `ruby:3.4.13-slim-trixie` |
| Java (Maven / Gradle) | `eclipse-temurin:21.0.13_9` jdk and jre, `maven:3.9.16-eclipse-temurin-21` / `gradle:8.14.9-jdk21-noble` |
| .NET 8 / 9 / 10 | SDK 8.0.428 / 9.0.321 / 10.0.405, ASP.NET 8.0.34 / 9.0.23 / 10.0.16 |
| Elixir | `hexpm/elixir:1.19.7-erlang-28.5.0.10-debian-trixie-20261123-slim` |
| Runtime bases | `alpine:3.25.1`, `debian:trixie-20261123-slim` |
| Svelte / Vite / TypeScript | 5.61.1 / 8.4.4 / 5.9.3 |
| Geist / Geist Mono | 5.3.1 / 5.3.1 |
| SQLite driver | modernc.org/sqlite 1.64.0 |
| go-git / go-keyring / x/crypto | 5.19.5 / 0.2.9 / 0.62.0 |

</details>

## Status

Hantra is an early release (v0.1). The core flow, from adding a server to
deploying, rolling back and reading logs, works end to end. Expect rough edges,
and please open an issue when you hit one.

## License

[MIT](LICENSE). Use it, change it, ship it.

---

<div align="center">
Made by <a href="https://naqara.dev">Naqara Dev</a>
</div>
