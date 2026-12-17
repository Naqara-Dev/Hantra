# Web portal

The web portal opens Hantra in a browser: on your phone, on a tablet, or on
another computer. It is the same interface, served by Hantra itself.

## Turn it on

1. Open **Settings, Web portal**.
2. Choose who can open it:
   - **This computer**: only the computer Hantra runs on, at `http://localhost:7420`.
   - **Network and VPN**: phones and computers on the same Wi-Fi, office
     network or Tailscale, over HTTPS.
3. Choose a password, at least 10 characters. You sign in with it from the
   browser.
4. Open one of the addresses Settings shows.

On **Network and VPN** your browser warns about the certificate the first time,
because Hantra made it itself. Settings shows the certificate's SHA-256
fingerprint; check that your browser shows the same one, then continue.

## Open it from anywhere

Pick the one that fits you.

### Tailscale (easiest)

[Tailscale](https://tailscale.com) connects your devices privately, free for
personal use.

1. Install Tailscale on the computer that runs Hantra and on your phone, and
   sign in to both with the same account.
2. In Hantra, choose **Network and VPN**.
3. On your phone, open the `https://100.x.y.z:7420` address Settings shows.

Nothing is open to the internet; only your own devices can connect.

Prefer a real certificate and a name? Keep **This computer** and run
`tailscale serve --bg 7420`. Then add the name it prints,
`<machine>.<tailnet>.ts.net`, under **More options, Extra host names**. Your
phone opens `https://<machine>.<tailnet>.ts.net`. Hantra refuses names it
wasn't told about, so this step is required.

### An always-on machine

Your laptop sleeps. A home server, a mini PC or a spare machine doesn't. Install
the headless build there and run the portal as a service:

```sh
curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh -s -- --server --service
hantra password
```

Or start it by hand:

```sh
hantra password
hantra serve -network
```

That machine builds your images, so it needs Docker. Projects come from git or
from a Docker image; a folder path means a folder on that machine.

Options for `hantra serve`:

| Flag | Meaning |
| --- | --- |
| `-network` | Let other devices connect, over HTTPS |
| `-port 7420` | Port to listen on |
| `-addr 10.0.0.5:7420` | Listen on one address only |
| `-tls-cert` and `-tls-key` | Use your own certificate instead of Hantra's |
| `-host hantra.example.com` | A name you open it by through a proxy or tunnel (repeatable) |
| `-no-tls` | Plain HTTP off this computer, only behind a TLS proxy or VPN |

### A tunnel or reverse proxy

Cloudflare Tunnel, Tailscale Funnel, Caddy or nginx can publish the portal under
your own domain. Keep Hantra on **This computer** (or `hantra serve` without
`-network`), point the tunnel at `http://localhost:7420`, and add the public
name under **More options, Extra host names** (or `-host`). Requests for any
other name are refused.

Putting the portal on the public internet is your choice. The password, the
throttle and HTTPS protect it, but a VPN like Tailscale keeps it invisible,
which is safer still.

## What the portal can and cannot do

Everything you do day to day works: projects, servers, env and secrets,
readiness checks, deploys, rollbacks, restarts, history and live logs.

A few things stay on the computer that runs Hantra:

- Showing or copying a saved secret value. You can still replace it.
- Native file pickers. In the browser you upload a key or `.env` file instead,
  and type folder paths.
- Changing the portal itself and AI assistant access.

## Security

- The password is stored as an Argon2id hash, never in plain text.
- Sessions live in memory, expire after 12 hours idle or 7 days in total, and
  end when you change the password or click **Sign out everywhere**.
- After 5 wrong passwords from one address, each try waits longer, up to 15
  minutes. Every check takes at least 400 ms and runs one at a time.
- Cookies are `HttpOnly` and `SameSite=Strict`, `Secure` over HTTPS.
- Requests from other websites are refused, and on **This computer** so are
  unknown host names, which blocks DNS rebinding.
- Strict Content Security Policy, no framing, no referrer.
- Settings lists every signed-in device with its address and last activity.
