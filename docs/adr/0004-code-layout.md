# 0004. Deviations from the suggested repository layout

Status: accepted, 2026-12-17

- `internal/errors` became `internal/apperr`, to avoid shadowing the standard
  library `errors` package in every file that needs both.
- Use cases live in `internal/core` and the Wails services in `internal/app`
  are thin wrappers. This keeps the core testable without a window and keeps
  generated bindings stable.
- `internal/dockerx`, `internal/sshx` and `internal/sysx` carry an `x` suffix
  for the same reason as `apperr`.
- The frontend has a development only fake backend (`npm run dev:mock`) in
  `frontend/src/mock` and `frontend/mock`. It is wired in only when Vite runs in
  `mock` mode and is not part of release builds.
