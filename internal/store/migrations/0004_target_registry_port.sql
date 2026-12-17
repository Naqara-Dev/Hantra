-- The port of the local Kamal registry an app was first deployed with. The
-- image name on the server includes it, so it must stay the same.
ALTER TABLE targets ADD COLUMN registry_port INTEGER NOT NULL DEFAULT 0;
