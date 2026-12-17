CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE vault_items (
  id         TEXT PRIMARY KEY,
  kind       TEXT NOT NULL,           -- ssh_key | git_token | git_ssh_key | env_secret
  scope      TEXT NOT NULL,           -- server:<id> | git:<id> | target:<id>
  name       TEXT NOT NULL,
  hint       TEXT NOT NULL DEFAULT '',-- non secret hint (public key fingerprint, last 4 chars)
  nonce      BLOB NOT NULL,
  ciphertext BLOB NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  revealed_at INTEGER
);
CREATE UNIQUE INDEX vault_items_scope_name ON vault_items(scope, name);

CREATE TABLE servers (
  id               TEXT PRIMARY KEY,
  name             TEXT NOT NULL,
  host             TEXT NOT NULL,
  port             INTEGER NOT NULL DEFAULT 22,
  user             TEXT NOT NULL DEFAULT 'root',
  auth_type        TEXT NOT NULL,     -- generated_key | existing_key
  key_ref          TEXT NOT NULL DEFAULT '',
  public_key       TEXT NOT NULL DEFAULT '',
  host_key         TEXT NOT NULL DEFAULT '',
  host_fingerprint TEXT NOT NULL DEFAULT '',
  key_installed    INTEGER NOT NULL DEFAULT 0,
  os               TEXT NOT NULL DEFAULT '',
  arch             TEXT NOT NULL DEFAULT '',
  ram_mb           INTEGER NOT NULL DEFAULT 0,
  disk_free_mb     INTEGER NOT NULL DEFAULT 0,
  disk_total_mb    INTEGER NOT NULL DEFAULT 0,
  docker_installed INTEGER NOT NULL DEFAULT 0,
  docker_version   TEXT NOT NULL DEFAULT '',
  last_checked_at  INTEGER NOT NULL DEFAULT 0,
  created_at       INTEGER NOT NULL
);

CREATE TABLE git_credentials (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  kind       TEXT NOT NULL,           -- token | ssh_key
  host       TEXT NOT NULL DEFAULT '',
  username   TEXT NOT NULL DEFAULT '',
  public_key TEXT NOT NULL DEFAULT '',
  secret_ref TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

CREATE TABLE projects (
  id               TEXT PRIMARY KEY,
  name             TEXT NOT NULL,
  source_type      TEXT NOT NULL,     -- local | git
  local_path       TEXT NOT NULL DEFAULT '',
  git_url          TEXT NOT NULL DEFAULT '',
  git_branch       TEXT NOT NULL DEFAULT '',
  git_cred_ref     TEXT NOT NULL DEFAULT '',
  framework        TEXT NOT NULL DEFAULT '',
  package_manager  TEXT NOT NULL DEFAULT '',
  app_port         INTEGER NOT NULL DEFAULT 3000,
  healthcheck_path TEXT NOT NULL DEFAULT '/',
  dockerfile_mode  TEXT NOT NULL DEFAULT 'generated', -- existing | generated
  managed_files    TEXT NOT NULL DEFAULT '{}',        -- path -> sha256 of what Hantra wrote
  created_at       INTEGER NOT NULL
);

CREATE TABLE targets (
  id           TEXT PRIMARY KEY,
  project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  server_id    TEXT NOT NULL DEFAULT '',
  service_name TEXT NOT NULL,
  domain       TEXT NOT NULL DEFAULT '',
  ssl          INTEGER NOT NULL DEFAULT 1,
  env_clear    TEXT NOT NULL DEFAULT '{}',
  secret_keys  TEXT NOT NULL DEFAULT '[]',
  setup_done   INTEGER NOT NULL DEFAULT 0,
  current_version TEXT NOT NULL DEFAULT '',
  created_at   INTEGER NOT NULL
);

CREATE TABLE deploy_runs (
  id           TEXT PRIMARY KEY,
  target_id    TEXT NOT NULL REFERENCES targets(id) ON DELETE CASCADE,
  kind         TEXT NOT NULL,         -- setup | deploy | rollback | restart | prune | lock_release | remove
  version      TEXT NOT NULL DEFAULT '',
  commit_info  TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL,         -- running | success | failed | cancelled
  stage        TEXT NOT NULL DEFAULT '',
  error_code   TEXT NOT NULL DEFAULT '',
  error_params TEXT NOT NULL DEFAULT '{}',
  log_path     TEXT NOT NULL DEFAULT '',
  stages       TEXT NOT NULL DEFAULT '[]',
  started_at   INTEGER NOT NULL,
  finished_at  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX deploy_runs_target ON deploy_runs(target_id, started_at DESC);
