---
description: "How to run Uptime Kuma behind Corvus: the proxy host on port 3001, WebSocket support, Trust Proxy and the Primary Base URL, a Login page in front of the dashboard, and letting its checks through to your other hosts."
keywords: [Uptime Kuma, reverse proxy, Trust Proxy, WebSocket, Socket.IO, status page, push URL, monitoring, exempt networks, security rules]
---

# Uptime Kuma behind Corvus

Uptime Kuma meets Corvus in two places. Its own dashboard is a web app that needs a proxy
host, and its checks of the sites you host here arrive as ordinary requests, so the
protection on those hosts applies to your monitor like it applies to anyone else. This
page covers both, so that the dashboard stays reachable and your own monitor does not get
challenged or banned.

!!! note "Checked against a running instance"
    The dashboard, the visitor address and the two paths below were tested against
    **Uptime Kuma 2.5.13** (`louislam/uptime-kuma:2`,
    `sha256:d4cc60d8f4f2b103425ae4206ddbb2f2cc8f01b3280c7b9f9b4f1a5dc9eb279e`) behind
    Corvus 1.10.15 on 2026-12-16, and the public-host routes in section 4 on 2026-12-18, on
    a Docker network the gateway reaches by container name. What follows is what those runs
    returned, not what the source implies.

## 1. Add the proxy host { #add-the-proxy-host }

Give Uptime Kuma its own subdomain such as `status.example.com`. Uptime Kuma does not
support a subdirectory: its
[reverse proxy wiki](https://github.com/louislam/uptime-kuma/wiki/Reverse-Proxy) says to
use a domain or subdomain instead.

Put the `uptime-kuma` service on the Docker network it shares with Corvus (see
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start))
and create a proxy host:

| Field | Value |
|---|---|
| Domains | `status.example.com` |
| Scheme | `http` |
| Host / IP | the Uptime Kuma container name, `uptime-kuma` |
| Port | `3001` |

In the **TLS** section, request a Let's Encrypt certificate (or pick an existing one) and
turn on **Force HTTPS**. See [Certificates](../proxy/certificates.md) if the host has no
certificate yet.

Once Corvus serves the dashboard, remove the published `3001:3001` port from the Uptime
Kuma service. Leaving it open exposes the dashboard over plain HTTP on your network, next
to the HTTPS address Corvus serves:

```yaml
services:
  uptime-kuma:
    networks:
      - proxy
#    ports:
#      - "3001:3001"   # remove once Corvus serves the dashboard

networks:
  proxy:
    external: true
```

## 2. WebSocket support { #websocket }

The dashboard is a single-page app that runs over Socket.IO: live monitor state, the
event log and the heartbeat chart all arrive over the same connection.

- **WebSocket support** is turned on by default for new proxy hosts.
- If you imported the host from Nginx Proxy Manager and WebSocket was off in NPM, it stays
  off after import, and the dashboard keeps reconnecting. Edit the host and turn
  **WebSocket support** on.
- With **WebSocket support** enabled and **Upstream timeout** left empty, Corvus raises the
  default upstream read/send timeout from 60 seconds to **1 hour**, so a quiet dashboard
  connection is not cut every minute. See
  [Forward target](../proxy/proxy-hosts.md#forward-target).

The Socket.IO client starts on HTTP long polling and upgrades to WebSocket afterwards, and
with **WebSocket support** off it is the upgrade that breaks, not the dashboard. In the test
run, a handshake to `/socket.io/?EIO=4&transport=websocket` answered `101 Switching
Protocols` with the setting on; with it off, Corvus dropped the upgrade headers and Uptime
Kuma answered `400` with `{"code":3,"message":"Bad request"}`, the browser's WebSocket
closed with an error, and Socket.IO fell back to polling. The dashboard kept updating
without a reload, but every update became its own HTTP request — eleven in the first six
seconds of a page load — and each one counts toward a **Rate limit policy** set on the host.

Uptime Kuma's server logs *"Origin (...) does not match host (...)"* and refuses the
connection when the browser's `Origin` header names a different host than the one the
request arrived on. Behind Corvus that check passes, because Corvus forwards the `Host`
header the browser sent, port included, rather than the address it was forwarded to. See
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).

## 3. Settings in Uptime Kuma { #uptime-kuma-settings }

Two settings make Uptime Kuma work behind a proxy. Both are in Uptime Kuma, not in Corvus.

- **Settings → Reverse Proxy → HTTP Headers → Trust Proxy** → **Yes**. With it on, Uptime
  Kuma reads the first `X-Forwarded-For` entry for the visitor's address, and its log
  shows the real visitor instead of the Corvus container. Corvus replaces
  `X-Forwarded-For` with the single verified visitor IP, so the first entry is the right
  one; see
  [What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).
  Whether the flag took effect is a comparison of two logs, not the shape of an address. Take
  the address Corvus records for a request in the [Traffic monitor](../operations/traffic.md)
  and the address Uptime Kuma logs for that same request. Measured that way, one request
  each from the same client: with **Trust Proxy** on, Uptime Kuma logged `IP = 172.21.0.1`
  and Corvus recorded `172.21.0.1` for it; with it off, Uptime Kuma logged `IP = 172.21.0.3`,
  the Corvus container, while Corvus still recorded `172.21.0.1`. Both addresses start with
  `172.`, so the prefix alone proves nothing either way — only the pair does.
  `172.21.0.1` was the Docker host gateway because that client ran on the Docker host; a
  visitor from elsewhere shows up with their own address.
- **Settings → General → Primary Base URL** → `https://status.example.com`. Notification
  links and the addresses Uptime Kuma puts on its pages then point at the public address
  instead of `http://localhost:3001`.

If you give a status page its own domain under the status page's **Domain Names**, add
that domain to the same proxy host as well. It is the same dashboard container, so it
needs no second host with a different forward target.

## 4. Sign-in and the dashboard { #sign-in }

Uptime Kuma signs users in over the WebSocket, not with an HTTP request. Failed attempts
therefore never appear as HTTP responses, and Corvus has nothing to count: the automatic
[ban](../security/bans.md) on failed sign-ins never triggers for this dashboard. That
makes the password the only thing in the way of someone who finds the subdomain, so turn
on Uptime Kuma's **Two Factor Authentication** under **Settings → Security** and use a
long password.

A Corvus **Login page** in front of the host adds a second layer ([Login page](../security/login-page.md)).
Two parts of Uptime Kuma have to keep working without a session, because the clients that
call them cannot sign in:

1. Edit the proxy host and open **Protection**.
2. Set **Require sign-in** to **Login page** and **Sign-in method** to **One PIN or password**
   or **Sign-in users**.
3. Under **Paths without sign-in**, add:
   - `/api/push/` for push monitors. The push URL Uptime Kuma shows for a monitor lives
     there, and any script that reports to it is a non-browser client.
   - `/api/badge/` if you embed a status badge in a README or a dashboard.
4. Click **Save & deploy**.

**Paths without sign-in** holds at most 20 entries, so check before you add more. Each
entry matches the start of the path as text, so end a prefix with `/`. Bans, security
rules and attack-pattern blocking still apply to the paths you list; see
[Paths without sign-in](../security/login-page.md#paths-without-sign-in).

In the test run the push path behaved exactly like that: with `/api/push/` in the list a
`curl` to `/api/push/<token>?status=up` answered `200 {"ok":true}` and the monitor went up;
with the entry removed, the same call answered `401 {"error":"login_required"}`.

A public status page behind the same **Login page** also works, but only once every path it
loads is open. With only `/api/push/` exempt, the page is dead for a visitor without a
session — every part answers `401`:

| Request | Without a session |
|---|---|
| `/status/<slug>` | `401` |
| `/api/status-page/<slug>` | `401` |
| `/api/status-page/heartbeat/<slug>` | `401` |
| `/api/status-page/<slug>/manifest.json` | `401` |
| `/assets/…` (the dashboard's own JS and CSS) | `401` |
| `/icon.svg`, `/apple-touch-icon.png`, `/favicon.ico` | `401` |
| `/dashboard` | `401` |

Add these seven entries next to `/api/push/`, click **Save & deploy**, and the status page
renders for an anonymous browser while `/dashboard` and `/api/badge/` stay behind the login
page:

```text
/api/push/
/status/
/api/status-page/
/assets/
/upload/
/icon.svg
/apple-touch-icon.png
/favicon.ico
```

That is eight entries out of twenty, and it opens `/assets/`, `/upload/` and
`/api/status-page/` for every status page you publish, including the static files the
dashboard itself loads. None of that is secret once a page is public, but it is a wide hole
in a gate you put there on purpose.

The simpler arrangement is a second proxy host for the public pages with no **Login page**:
`public-status.example.com` → `uptime-kuma:3001`, next to the dashboard on
`status.example.com` behind the Login page. It needs no exempted path for the status page at
all. It does not protect the
dashboard: the second host forwards to the same `uptime-kuma:3001`, so every route the
dashboard uses is reachable through the public hostname too. Measured on the same instance,
through the host without a Login page:

| Request on the public host | Result |
|---|---|
| `/dashboard` | `200`, Uptime Kuma's own HTML |
| `/socket.io/?EIO=4&transport=polling` | `200` with a Socket.IO session |
| `/socket.io/?EIO=4&transport=websocket` | `101 Switching Protocols` |

The same three requests on the host with the **Login page** answered `401
{"error":"login_required"}` from Corvus instead. Through the public host the gate is Uptime
Kuma's own sign-in: over that Socket.IO session a wrong password answered
`{"ok":false,"msg":"authIncorrectCreds"}` and the right one signed in. So treat the public
host as a public dashboard — turn on **Two Factor Authentication**, use a long password, and
do not count the separate hostname as protection. Use the two-host arrangement to keep the
status page public without exempting eight paths, not to hide the dashboard.

## 5. Let Uptime Kuma's checks through to your other hosts { #monitoring-other-hosts }

Everything in this section is about the other direction: Uptime Kuma calling the sites you
host behind Corvus. From Corvus's side those are ordinary visitors, and some protection
treats them as hostile.

- An HTTP(s) or keyword check of a host with **Under attack mode** on, or of a path a
  **Challenge** rule matches, receives the challenge page instead of your app. Uptime Kuma
  reports the monitor as down: the challenge page is served with `403`, which fails HTTP(s)
  and keyword checks alike.
  Non-browser clients cannot pass a challenge; see
  [Challenge & under attack](../security/challenge.md).
- A check of a path that does not exist gets a `404`, and a keyword check of a page that
  moved gets a `4xx` too. With **Also ban suspected scanners** on, those responses count
  toward a [ban](../security/bans.md) and the monitor's address is blocked from every host
  behind the gateway.

The fix is two entries, made once:

1. Look in the [Traffic monitor](../operations/traffic.md) for the address Corvus sees for
   the checks. Take it from a request to a monitored host, not from Uptime Kuma's own log,
   which shows what Uptime Kuma believes the visitor address is.
2. Add that address or network to **Exempt networks** on the [Bans](../security/bans.md)
   page, so it is never banned automatically.
3. Add the [Let monitoring through](../security/rules.md#common-recipes) rule — IP address
   **is in** that address → **Allow** — at the top of the
   [security rules](../security/rules.md), so checks are never challenged or rate-limited.
   An **Allow** rule skips later rules, exploit blocking and rate limits for the requests
   it matches.

Push monitors are a separate case. When a push client keeps sending a token that no longer
exists, `/api/push/` answers `404` every time, and there are many such clients on many
addresses, so an exemption per address does not help. List `status.example.com/api/push/`
under **Hosts and paths left out of scanner detection** instead; those `404` responses then
stop counting toward a scanner ban. That list only removes the responses from the scanner
count — attack blocking, rules and rate limits still apply, which is what you want here
([details](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection)).

!!! warning "When Uptime Kuma runs on the same server"
    If Uptime Kuma is on the same Docker host as Corvus and checks your sites through
    their public domains, Corvus may see the Docker bridge gateway (`172.18.0.1`, or a
    similar address) instead of the container. Allowing that address lets in everything
    else that reaches the published ports, because Docker's userland proxy makes outside
    connections look like they come from the gateway. See the
    [Docker gateway warning](../proxy/proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol).

    The safer arrangement is to skip the public address for checks of your own services:
    point the monitor at the container name and its internal port with a **TCP port**
    monitor, or at `http://<container>:<port>/` with an HTTP(s) monitor, and let Corvus
    keep protecting the public side unmodified.

## 6. Check that it worked { #check-that-it-worked }

Test from outside your local network (for example, mobile data):

- `https://status.example.com/` loads the dashboard, and a monitor's heartbeat chart
  updates without a reload while you watch it. That holds with **WebSocket support** on and
  off; with it off, the browser's network tab shows a long stream of `socket.io` polling
  requests instead of one connection.
- Uptime Kuma's event log shows the same address for the connection you just made as the
  [Traffic monitor](../operations/traffic.md) recorded for that request. If it shows the
  Corvus container's address instead (in the test run `172.21.0.3` while Corvus recorded
  `172.21.0.1`), **Trust Proxy** is still off. Do not go by the `172.` prefix: an address
  that starts with `172.` can be either one.
- A push URL called with `curl` turns its monitor green:

  ```bash
  curl "https://status.example.com/api/push/<your-push-token>?status=up&msg=OK"
  ```

  This also works with a Corvus **Login page** in front of the host, because
  `/api/push/` is under **Paths without sign-in**.
- A monitor checking a host with **Under attack mode** on reports the real page, not the
  challenge, once the **Allow** rule is in place.
- In the **Traffic monitor**, the checks appear with the address you exempted, and the
  dashboard's own requests appear with your real visitor IP.
