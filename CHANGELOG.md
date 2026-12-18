# Changelog

What changed in each release of Hantra. The newest is on top.

## 0.1.2 (2026-12-18)

### Adding a server
- Pick an SSH key from the list of keys in ~/.ssh, type its path, or paste the key itself. Keys with a passphrase ask for it right away.

### Adding a project
- Type the project folder's path with completion, or pick one of the recent projects Hantra finds on your computer.
- Paste a repository link straight from the browser, or a whole git clone command. A branch in the link is picked for you, and branches load on their own.
- Already using Kamal? The env vars, secrets, app name and server from your config/deploy.yml come along, so Hantra can take over the app Kamal already runs.
- The domain hint now names the IP to put in the A record.

### Env and secrets
- The .env files in the project folder can be imported with one click.
- A new readiness check lists the secrets that still have no value.

### First start
- Hantra notices on its own when Docker starts, and can start Docker Desktop, OrbStack or Colima for you.
- The deploy engine download starts by itself.
- The vault passphrase tells you how many characters are missing and when the two entries differ.

## 0.1.1 (2026-12-18)

- Hantra now tells you when a new version is out. Update and restart from the app, skip a version, or turn the check off in Settings.
- hantra update updates the command line and server version.
- The install script stops with a clear message when it can't find a release.

## 0.1.0 (2026-12-18)

- First release: build on your computer, deliver to your own server with Kamal, with a vault for keys and secrets, readiness checks, rollbacks, app logs and a web portal.
