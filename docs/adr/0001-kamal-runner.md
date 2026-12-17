# 0001. Run Kamal inside Docker on the user's computer

Status: accepted, 2026-12-17

## Context

Hantra must deploy with Kamal 2 without asking the user to install Ruby, and
without leaving anything on the server beyond Docker, kamal-proxy and the app.

## Decision

- Kamal runs from the pinned image `ghcr.io/basecamp/kamal:v2.12.0`, started by
  Hantra with `docker run --rm --network host`, the project mounted at
  `/workdir` and the Docker socket mounted so `kamal build` can use the local
  daemon.
- `--network host` lets Kamal reach the local registry `localhost:5555` that it
  tunnels to the server over SSH. Kamal shares one registry container,
  `kamal-docker-registry`, across every Kamal project on the machine and reuses
  it whatever port it was started on, so Hantra reads that port and writes it
  into the config instead of replacing the container.
- Hantra writes `secrets` and a copy of `deploy.yml` into a private temporary
  folder mounted read-only at `/hantra`. The copy points `hooks_path` and
  `secrets_path` there and Kamal runs with `-c /hantra/deploy.yml
  --skip-hooks`, so a repo's `.kamal/hooks` or `.kamal/secrets-common` never
  runs on the user's computer.
- Secrets are passed as `-e NAME` with the value only in the child process
  environment, never in argv. The secrets file contains `NAME=$NAME` lines only.
- Every command passes `--version` explicitly, because folders without git
  cannot give Kamal a commit hash.
- Removing an app uses `kamal app remove`. `kamal remove` would also take down
  kamal-proxy, which every app on the server shares.
- Live app logs do not use `kamal app logs -f`: it shells out to an `ssh`
  binary that has neither Hantra's key nor the pinned host key. Hantra follows
  `docker logs` over its own SSH connection instead.
- Each run uses a named container `hantra-<runId>`; cancelling kills it.
- Hantra talks to Docker through the `docker` CLI rather than the Engine API so
  the active docker context (Docker Desktop, OrbStack, Colima) is respected.

## Consequences

- The first run downloads the Kamal image once (about 200 MB).
- `internal/e2e` runs real Kamal against throwaway servers in Docker, so the
  points above are checked, not assumed.
- Log parsing depends on Kamal's output. The patterns in
  `internal/kamal/patterns.go` are tested against synthetic logs in
  `internal/kamal/testdata/logs`. Milestone M0 must replace them with captured
  real output.
