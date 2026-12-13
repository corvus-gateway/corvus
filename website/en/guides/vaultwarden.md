---
description: "How to put Vaultwarden behind Corvus: the proxy host, DOMAIN and IP_HEADER, an admin-page security rule, and a rate limit — without breaking the browser extension or the mobile and desktop apps."
keywords: [Vaultwarden, Bitwarden, reverse proxy, admin page, security rules, rate limit, WebSocket, X-Real-IP]
---

# Vaultwarden behind Corvus

Vaultwarden is a lightweight Bitwarden-compatible server and a common self-hosted
password manager. This page walks through one proxy host for it, using the rules
and rate limits you already have in Corvus to keep `/admin` private and slow down
password guessing. The browser extension and the mobile and desktop apps can't
solve a browser challenge, so the last section covers what not to put in front of
the whole host.

## 1. Add the proxy host

Create a proxy host for your Vaultwarden domain:

| Field | Value |
|---|---|
| Scheme | `http` |
| Host / IP | the Vaultwarden container name, for example `vaultwarden` (or its LAN IP if it runs on another machine) |
| Port | `80` for the official container (the port inside the container, not a published one); `8000` for an install without Docker |

For the container setup, Corvus must share a Docker network with Vaultwarden: add
that network to the `corvus` service, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Use the container name and the port Vaultwarden listens on **inside** the
container, not a published one.

Get a Let's Encrypt certificate and turn on **Force HTTPS**: a password manager
should never travel over plain HTTP. See
[Certificates](../proxy/certificates.md) if the host has no certificate yet.

## 2. Set DOMAIN and check IP_HEADER

In Vaultwarden's environment, set `DOMAIN` to the full public URL, for example:

```env
DOMAIN=https://vault.example.com
```

Vaultwarden uses it for invites and links. Corvus sets `X-Real-IP` to the verified
visitor address, which is also Vaultwarden's default `IP_HEADER`, so Vaultwarden
logs the real visitor rather than the Corvus container. See
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).
If you changed `IP_HEADER` in Vaultwarden, set it back to `X-Real-IP`.

**WebSocket support** is on for new hosts, so live sync (`/notifications/hub`)
needs no extra location. With no upstream timeout set, idle connections stay open
for 1 hour. Hosts imported from Nginx Proxy Manager keep NPM's setting, so check
it on those. See [Forward target](../proxy/proxy-hosts.md#forward-target).

## 3. Keep /admin private with a security rule

The admin page exists only when `ADMIN_TOKEN` is set in Vaultwarden; if you don't
need it, leave `ADMIN_TOKEN` unset. If you do use it, Vaultwarden's proxy examples
show how to limit `/admin` at the proxy. In Corvus, add a security rule on this host
(under **Security → Security rules**):

| Field | Value |
|---|---|
| When — group 1, condition 1 | **Path** **starts with** `/admin` |
| When — group 1, condition 2 | **IP address** **is not in** your home or VPN ranges (for example `192.168.0.0/16`, `10.0.0.0/8`, or an [IP list](../security/ip-lists.md)) |
| Then | **Block** |
| Applies to | **Selected hosts** → this Vaultwarden host |

All conditions in one group must match (**and**), so the rule blocks `/admin`
only from outside your trusted ranges. Put the **Block** rule **above** any
**Allow** rule: rules are checked top to bottom and the first matching Block or
Allow stops evaluation, so an earlier Allow would let the request through and
skip later rules. See the "Only my home network or VPN" recipe in
[Security rules](../security/rules.md#common-recipes).

Watch out for the Docker bridge gateway (for example `172.17.0.1` or `172.18.0.1`):
if the range you allow includes it, everyone whose traffic arrives through Docker's
userland proxy can reach `/admin`. Read the
[Docker gateway warning](../proxy/proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol)
before allowing a range.

Start with **Log** instead of **Block** if you want to verify who would be
blocked first; Log records the match and continues. Check the
[Traffic monitor](../operations/traffic.md) to see which address Corvus actually
sees for a visitor on your network — NAT loopback, IPv6 or Docker's userland
proxy can make it different from the LAN address you expect.

## 4. Slow down password guessing

Create a rate limit policy under **Traffic → Rate limits**, then attach it to this host on the proxy host form under **Protection → Rate limit policy**. Start a
new policy in **Observe mode**: nothing is blocked, but would-be blocks show in
the Traffic monitor. Watch it for a few days, then turn enforcement on. See
[Rate limits and bans](../security/bans.md).

Do not put a **challenge**, **Under attack mode**, **Password protection** or the
Corvus **Login page** in front of the whole host. The browser extension, desktop
app and mobile apps cannot solve a browser challenge or sign in to a login page,
so they would be locked out. See
[Challenge & under attack](../security/challenge.md) and
[Login page](../security/login-page.md#paths-without-sign-in). To keep the host
to your own people, use the IP-based rule from section 3 instead.

Vaultwarden attachments and Sends can exceed Corvus's default 100 MB upload
limit. Set the host's **Maximum upload size** to about 525 MB if you use them.

## 5. Check that it worked

- Open the vault in a browser from outside your network and sign in; live updates
  should work without a manual refresh (WebSocket).
- Sign in with the browser extension and the mobile app: they must not be asked
  to solve a challenge or sign in to a Corvus login page.
- From outside your trusted ranges, open `/admin`: it should be blocked. From
  inside, it should open; try again from mobile data to confirm the outside case.
- In Vaultwarden's logs, your sign-in should show your real public IP, not the
  Corvus container's address.
