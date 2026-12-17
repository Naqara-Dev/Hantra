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
  tunnels to the server over SSH.
- Secrets are passed as `-e NAME` with the value only in the child process
  environment, never in argv. `.kamal/secrets` contains `NAME=$NAME` lines only.
- Every command passes `--version` explicitly, because folders without git
  cannot give Kamal a commit hash.
- Each run uses a named container `hantra-<runId>`; cancelling kills it.
- Hantra talks to Docker through the `docker` CLI rather than the Engine API so
  the active docker context (Docker Desktop, OrbStack, Colima) is respected.

## Consequences

- The first run downloads the Kamal image once (about 200 MB).
- Log parsing depends on Kamal's output. The patterns in
  `internal/kamal/patterns.go` are tested against synthetic logs in
  `internal/kamal/testdata/logs`. Milestone M0 must replace them with captured
  real output.
