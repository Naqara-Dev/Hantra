<div align="center">

<img src="build/appicon.png" width="96" alt="Hantra" />

# Hantra

**Build locally. Deliver anywhere.**

A small desktop app that ships your web apps to your own server.
No terminal, no YAML, no registry, no monthly platform bill.

[Features](#features) &nbsp;|&nbsp; [How it works](#how-it-works) &nbsp;|&nbsp; [Security](#security) &nbsp;|&nbsp; [AI assistants](#ai-assistants) &nbsp;|&nbsp; [Development](#development)

<img src="docs/assets/project.png" alt="A project in Hantra, ready to deploy" width="860" />

</div>

## Why

Platforms make deploying easy and then charge for every app, seat and gigabyte.
A $5 VPS can run a dozen apps, but getting there means Dockerfiles, SSH keys,
registries, reverse proxies, TLS and a lot of YAML.

Hantra does that part for you. Pick a folder or a git repository, pick a server,
press **Deploy**. Under the hood it uses [Kamal 2](https://kamal-deploy.org),
the same zero-downtime tool behind Basecamp and HEY, so nothing about your
setup is proprietary. You can walk away from Hantra any day and keep deploying
with plain Kamal.

## Features

<table>
<tr>
<td width="50%" valign="top">

**One click deploys**
Next.js, Vite, Node servers and static sites are detected and get a tuned,
multi-stage Dockerfile. Already have a Dockerfile? Hantra uses yours.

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

## How it works

```
 your computer                                   your server
 ┌──────────────────────────────┐                ┌───────────────────────────┐
 │ Hantra                       │                │ Docker                    │
 │  ├─ builds the image locally │   SSH tunnel   │  ├─ kamal-proxy (80, 443) │
 │  ├─ runs Kamal in Docker     │ ─────────────► │  └─ your app containers   │
 │  └─ local registry :5555     │                │                           │
 └──────────────────────────────┘                └───────────────────────────┘
```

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
- **No telemetry.** Hantra talks to Docker, your servers, your git host and the
  registries that serve its pinned images. Nothing else.

## AI assistants

Hantra speaks the [Model Context Protocol](https://modelcontextprotocol.io), so
Claude Code, Cursor and other MCP clients can check readiness, read run logs and,
if you allow it, deploy, roll back or restart your projects.

- Off by default. Choose **Read only** or **Can deploy** in Settings.
- With **Can deploy**, every change waits for your click in Hantra unless you
  turn that off.
- Secret values, keys and tokens are never available to assistants.

```sh
claude mcp add hantra -- /Applications/Hantra.app/Contents/MacOS/Hantra mcp
```

See [docs/en/assistants.md](docs/en/assistants.md) for other clients and the
full tool list.

## Requirements

- macOS, Windows or Linux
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

# checks
go test ./internal/...
go vet ./...
cd frontend && npm run check && npm run check:i18n && npm test

# release build
wails3 build
```

UI text lives in `frontend/scripts/messages.py`, which writes
`frontend/messages/en.json` and `id.json`. `npm run check:i18n` fails on
missing keys, literal text in components and em or en dashes.

Set `HANTRA_DATA_DIR` to keep a development database away from your real one.

<details>
<summary><b>Project layout</b></summary>

```
main.go                 window, services, `hantra mcp` bridge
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
| Svelte / Vite / TypeScript | 5.61.1 / 8.4.4 / 5.9.3 |
| Geist / Geist Mono | 5.3.1 / 5.3.1 |
| SQLite driver | modernc.org/sqlite 1.64.0 |
| go-git / go-keyring / x/crypto | 5.19.5 / 0.2.9 / 0.62.0 |

</details>

## Status

Hantra is an early release (v0.1). The core flow, from adding a server to
deploying, rolling back and reading logs, works end to end. Expect rough edges,
and please open an issue when you hit one.

---

<div align="center">
Made by <a href="https://naqara.dev">Naqara Dev</a>
</div>
