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

## Connect a client

The Hantra app must be running. Clients launch `Hantra mcp`, a small bridge that
relays to the app over a socket in your data folder (readable only by you). If
the app is closed, the bridge opens it in the background.

**Claude Code**

```sh
claude mcp add hantra -- /Applications/Hantra.app/Contents/MacOS/Hantra mcp
```

**Cursor, Claude Desktop and other clients**

```json
{
  "mcpServers": {
    "hantra": {
      "command": "/Applications/Hantra.app/Contents/MacOS/Hantra",
      "args": ["mcp"]
    }
  }
}
```

Settings shows both snippets with the right path for your installation.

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
