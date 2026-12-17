# AI assistants (MCP)

Hantra includes a [Model Context Protocol](https://modelcontextprotocol.io)
server, so assistants such as Claude Code and Cursor can look at your projects
and, if you allow it, deploy them.

## Turn it on

Open **Settings, AI assistant access** and pick a level:

| Level | What an assistant can do |
| --- | --- |
| Off (default) | Nothing. Hantra does not listen. |
| Read only | List projects, servers and runs, check readiness, read run logs, test a server connection. |
| Can deploy | Everything above, plus deploy, roll back and restart. |

With **Can deploy**, the option **Ask me before every deploy, rollback or
restart** is on by default. Hantra then shows a dialog naming the assistant and
the project, and the action only starts after you click **Allow**. A request
nobody answers is dropped after two minutes.

On a machine without a window, set the level from the command line, then start
or restart `hantra serve`:

```sh
hantra assistants read      # or: deploy, off
```

Approval dialogs then appear in the web portal.

## Connect a client

Clients start `hantra mcp`, a small bridge that relays to Hantra over a socket
in your data folder that only your user can open. If the desktop app is closed,
the bridge opens it in the background. With the headless build, keep
`hantra serve` running.

**Settings, AI assistant access** shows the exact command for your
installation. These are the usual paths:

| Installed with | Executable |
| --- | --- |
| macOS app | `/Applications/Hantra.app/Contents/MacOS/hantra` |
| Windows installer | `C:\Users\<you>\AppData\Local\Programs\Hantra\hantra.exe` |
| Linux `.deb` or `.rpm` | `/usr/bin/hantra` |
| Linux AppImage (install script) | `/home/<you>/.local/share/hantra/Hantra.AppImage` |
| Headless on macOS or Linux | `/usr/local/bin/hantra` |
| Headless on Windows | `C:\Users\<you>\AppData\Local\Hantra\bin\hantra.exe` |

Use the full path. Most clients do not expand `~` or `%LOCALAPPDATA%`, and JSON
needs every backslash written twice. The samples below use the macOS path;
swap in yours.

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

Leave out `--scope user` to add Hantra to the current project only.

### Claude Desktop

Open **Settings, Developer, Edit Config**, or edit the file directly:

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

On Windows:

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

Restart Claude Desktop afterwards.

### Cursor

Add this to `~/.cursor/mcp.json` for every project (on Windows
`%USERPROFILE%\.cursor\mcp.json`), or to `.cursor/mcp.json` in one project:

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

On Windows, run **MCP: Add Server** from the Command Palette, choose
**Command (stdio)** and enter
`C:\Users\<you>\AppData\Local\Programs\Hantra\hantra.exe mcp`.

Or put it in `.vscode/mcp.json` for one workspace:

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

Edit `~/.codeium/windsurf/mcp_config.json` (on Windows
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

Or add it to `~/.codex/config.toml` yourself:

```toml
[mcp_servers.hantra]
command = "/Applications/Hantra.app/Contents/MacOS/hantra"
args = ["mcp"]
```

### Any other client

Hantra is a standard stdio server. Most clients accept this shape:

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

### Check the connection

Ask the assistant to "list my Hantra projects". If it says Hantra is not
running or access is off, open Hantra and pick **Read only** or **Can deploy**
in **Settings, AI assistant access**.

## Tools

| Tool | Level | Description |
| --- | --- | --- |
| `list_projects` | read | Projects with server, address, live version and last run |
| `get_project` | read | One project, including env variable names (never values) |
| `list_servers` | read | Servers with OS, Docker, disk and app count |
| `check_server` | read | Connect over SSH with the pinned key and refresh facts |
| `check_ready` | read | Everything a deploy needs, with what to fix |
| `list_runs` | read | Recent runs, newest first |
| `get_run` | read | Status, stages and error of a run |
| `get_run_log` | read | The tail of a run log, secrets already masked |
| `deploy` | deploy | Build and ship a project, returns a run id |
| `rollback` | deploy | Switch back to an earlier version |
| `restart` | deploy | Restart the running containers |

## What assistants never get

Secret values, SSH private keys, git tokens, the vault passphrase, and any way
to add servers, change secrets or delete things. Those stay in the app, behind
your hands.

## Protocol

Hantra supports the stateless 2026-07-28 revision (`server/discover` and
per-request `_meta`) and the earlier `initialize` handshake (2025-11-25,
2025-06-18, 2025-03-26) over stdio.
