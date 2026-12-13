---
description: "How to put Immich behind Corvus: the forward target on port 2283, IMMICH_TRUSTED_PROXIES, raising the upload limit past the 100 MB default, and the request-body and timeout settings that keep phone uploads working."
keywords: [Immich, reverse proxy, upload, 413, 100 MB, timeout, WebSocket, IMMICH_TRUSTED_PROXIES]
---

# Immich behind Corvus

Immich is a self-hosted photo and video library, and the FAQ names it as one of
the apps people put behind Corvus. This page walks through one proxy host for it.
The two things that usually go wrong are phone uploads failing with `413` and the
server logging the Corvus container's address instead of the visitor's. Both are
covered below; the rest of the setup is the same as any other host.

## 1. Add the proxy host

Create a proxy host for a domain of its own, for example `photos.example.com`:

| Field | Value |
|---|---|
| Scheme | `http` |
| Host / IP | the Immich server container, `immich_server` in Immich's compose file (or its LAN IP if it runs on another machine) |
| Port | `2283` |

Corvus must share a Docker network with Immich: add that network to the `corvus`
service, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Use the container name and the port Immich listens on inside the container, not a
published one. Give Immich its own (sub)domain rather than a path under another
host — serve it at the root of its domain.

Get a Let's Encrypt certificate and turn on **Force HTTPS**: photo libraries
carry private data. See [Certificates](../proxy/certificates.md) if the host has no
certificate yet.

## 2. Tell Immich to trust Corvus

Immich only trusts `X-Forwarded-For` and the other forwarded headers from proxies
listed in `IMMICH_TRUSTED_PROXIES`. Corvus replaces `X-Forwarded-For` with the
single verified visitor IP and sets `X-Real-IP` to the same address, so Immich
sees the real visitor instead of the Corvus container. See
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).

Add the address Corvus connects from to Immich's environment. Which address
depends on the setup:

| Setup | Address to put in `IMMICH_TRUSTED_PROXIES` |
|---|---|
| Shared Docker network | The Corvus container's address on that network, or the network's subnet |
| Immich on another machine | The Corvus server's LAN address |

`IMMICH_TRUSTED_PROXIES` is a comma-separated list of IPs (or CIDR ranges). On a shared Docker network Corvus connects from its own container address:
`docker network inspect <network>` shows it. In Immich, set **External Domain** (**Administration → Settings → Server
Settings → External Domain**) to the same public URL (`https://photos.example.com`).
It changes generated shared links and notification emails; it does not set what
the mobile app connects to. Restart Immich after changing its
environment. See Immich's
[reverse proxy documentation](https://docs.immich.app/administration/reverse-proxy)
and [environment variables](https://docs.immich.app/install/environment-variables).

## 3. Raise the upload limit

Corvus's default **Maximum upload size** is 100 MB. A phone video is often
bigger, and the upload then fails with `413`. On the proxy host, set **Maximum
upload size** to `0` (no limit) or to a few GB — Immich's own Nginx example uses
`50000M`. Uploads stream straight to Immich and do not wait in `/tmp`.

**Request body inspection** does not need to be turned off: bodies above its
size limit pass through and are recorded as not inspected. Leave it on.

If Cloudflare is in front of Corvus, Cloudflare's own upload limit applies
first, so a large upload can fail before it reaches Corvus. On the Free and Pro
plans Cloudflare accepts at most 100 MB per request, also through a Cloudflare
Tunnel, so a bigger video fails there with 413. Upload large videos over your LAN
or VPN, or don't route this host through Cloudflare. Check the
[Cloudflare per-plan limits](https://developers.cloudflare.com/fundamentals/manageable-resources/plan-limits/)
and see [Corvus behind a Cloudflare Tunnel](cloudflare-tunnel.md).

## 4. Timeouts and WebSocket

Immich's Nginx example sets 600 s read and send timeouts for long uploads. With
**WebSocket support** on (the default for new hosts) and **Upstream timeout**
empty, Corvus already waits 1 hour, so nothing needs changing. Hosts imported
from Nginx Proxy Manager keep NPM's WebSocket setting, so an imported host can
have it off and fall back to the 60 s timeout. Turn WebSocket on — Immich uses
it for live updates anyway — or set **Upstream timeout** to at least 600
seconds, since a small value still cuts long uploads off. See
[Forward target](../proxy/proxy-hosts.md#forward-target).

## 5. What not to turn on for the whole host

Immich's mobile app cannot pass a browser challenge. Do not turn on
**Under attack mode** or an **Access queue** for this host. A **Login page** or
**Password protection** in front of the whole host locks the apps out too. To
keep the library to your own people, use a security rule instead, such as
[Only my home network or VPN](../security/rules.md#common-recipes) or
[Only visitors from my country](../security/rules.md#common-recipes). See
[Challenge & under attack](../security/challenge.md#challenge-with-a-rule) and
[Login page](../security/login-page.md#paths-without-sign-in).

## 6. Check that it worked

- Upload a large phone video: it should finish without a `413`.
- Open the library from outside your network: live updates should work without
  a manual refresh (WebSocket).
- Sign in with the mobile app: it must not be asked to solve a challenge or sign
  in to a Corvus login page.
- In Immich's logs and the Corvus **Traffic monitor**, a visit should show your
  real public IP, not the Corvus container's address.
