# 0002. One vault key, items encrypted in SQLite

Status: accepted, 2026-12-17

## Context

The spec requires that secret values never touch the disk in plain text, never
appear in logs or the UI after saving, and that SQLite holds references only.

## Options

1. One keychain entry per secret.
2. One random 256-bit vault key, items encrypted with AES-256-GCM in SQLite.

Per-item keychain entries scale badly (prompts on some platforms, no listing,
size limits on Windows) and give no answer for machines without a keychain.

## Decision

Option 2.

- The vault key is either stored in the OS keychain (service `Hantra`, account
  `vault-key`), or wrapped with a key derived from a passphrase using Argon2id
  (t=3, m=64 MiB, p=4) and a random salt.
- Each item is sealed with AES-256-GCM and a fresh nonce. The associated data is
  `id|kind|scope|name`, so a ciphertext cannot be moved to another row.
- Passphrase mode locks after inactivity (15 minutes by default) and wipes the
  key from memory.
- Before any log line leaves the deploy runner, every active secret is replaced
  with `••••` (`internal/redact`, unit tested).
- Values are revealed only on an explicit user action and auto-hide after
  10 seconds; copies clear the clipboard after 30 seconds.

## Consequences

- Losing the passphrase loses the vault. The UI says so when it is set.
- A database copied to another machine is useless without the keychain entry
  or the passphrase.
