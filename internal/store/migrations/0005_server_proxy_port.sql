-- When another web server (nginx, Caddy, Apache) already serves sites on
-- ports 80 and 443, kamal-proxy runs on 127.0.0.1 at this port instead and
-- the existing web server forwards to it. 0 means kamal-proxy owns 80/443.
ALTER TABLE servers ADD COLUMN proxy_port INTEGER NOT NULL DEFAULT 0;
