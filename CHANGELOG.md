# Changelog

What changed in each release of Hantra. The newest is on top.

## 0.1.4 (2026-12-18)

### After a deploy
- Hantra opens the site's address the way a visitor would. If it doesn't open, the deploy panel says why and what to change: a redirect loop from Cloudflare's Flexible mode, a missing certificate, Cloudflare unable to reach the server, or an error from the app.
- The readiness list runs the same check once the app is live. Before the first deploy of a domain behind Cloudflare, it reminds you to use Full (strict) and leave Always Use HTTPS off.
- Open site, and every other link to a website, now opens in your browser. In the desktop app these links did nothing.

### Behind the server's web server
- For a domain behind Cloudflare, the block for nginx or Apache takes the visitor's HTTPS and IP from Cloudflare, so it works with Flexible and with Full (strict).
- The block comes with the command that tests the config before reloading, so a mistake never takes your other sites down. The Apache block names the modules it needs.
- If the port you pick is taken, Hantra fills in the next free one.

## 0.1.3 (2026-12-18)

### Servers that already run other things
- The server page lists what else runs there: Docker Compose projects, Kamal apps, other containers, and the web server with its domains. Hantra only reads them.
- New Web traffic setting: run kamal-proxy behind the server's own nginx, Caddy or Apache, on a local port. Existing sites keep running, and the project's Configuration shows the block to add to your web server. Hantra never edits it.
- The ports check names what holds port 80 or 443. It no longer suggests stopping a web server that still serves sites, and only offers a stop command for one that shows nothing but its welcome page.
- A domain behind Cloudflare's proxy no longer counts as pointing to the wrong place.

### Adding a server
- Test connection on the first step shows whether the server answers, how fast, and which SSH server it runs, before anything is set up.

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
