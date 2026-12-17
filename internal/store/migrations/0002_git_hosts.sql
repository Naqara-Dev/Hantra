-- Any git host: provider preset, optional private CA, pinned SSH host keys.
ALTER TABLE git_credentials ADD COLUMN provider TEXT NOT NULL DEFAULT '';
ALTER TABLE git_credentials ADD COLUMN ca_cert TEXT NOT NULL DEFAULT '';

CREATE TABLE git_host_keys (
  host       TEXT PRIMARY KEY, -- "host" or "host:port" when the port is not 22
  key        TEXT NOT NULL,    -- authorized_keys line
  created_at INTEGER NOT NULL
);
