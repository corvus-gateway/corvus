---
description: "How to run Paperless-ngx behind Corvus: proxy host setup on port 8000, PAPERLESS_URL to avoid Django CSRF 403 errors, real client IPs with X-Real-IP, WebSocket status updates, upload size, and /api/ exemptions."
keywords: [Paperless-ngx, reverse proxy, PAPERLESS_URL, CSRF, X-Real-IP, PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER, WebSocket, Docker]
---

# Paperless-ngx behind Corvus

Paperless-ngx is a self-hosted document archive that runs behind Django. The main
pitfall behind a reverse proxy is `PAPERLESS_URL`: without it, Django rejects sign-in
`POST` requests with `403` (*"CSRF verification failed"*). This guide walks through
the proxy host, the Paperless environment variables, real client IP handling, and how
to keep mobile apps and upload scripts working.

## 1. Add the proxy host { #add-the-proxy-host }

Serve Paperless-ngx at the root of its own subdomain (such as `docs.example.com`)
rather than a subpath: `PAPERLESS_URL` cannot include a path, and running on a subpath
requires extra `PAPERLESS_FORCE_SCRIPT_NAME` and prefix-stripping configuration.

Put the Paperless `webserver` container on a Docker network it shares with Corvus (see
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start))
and create a proxy host:

| Field | Value |
|---|---|
| Domains | `docs.example.com` |
| Scheme | `http` |
| Host / IP | the Paperless web container name, for example `webserver` |
| Port | `8000` (Paperless's default `PAPERLESS_PORT`) |

In the **TLS** section, request a Let's Encrypt certificate (or select an existing one)
and turn on **Force HTTPS**. See [Certificates](../proxy/certificates.md) if the host
has no certificate yet.

## 2. Set PAPERLESS_URL { #paperless-url }

Corvus terminates TLS and forwards to Paperless over plain `http`. Without
`PAPERLESS_URL`, Django's CSRF origin check compares the browser's `https://` origin
against the plain `http://` connection it sees, and sign-in fails with `403`
(*"CSRF verification failed. Origin checking failed ... does not match any trusted origins"*).

Set `PAPERLESS_URL` in your Paperless `docker-compose.yml` or `docker-compose.env`
(see the [Paperless-ngx configuration reference](https://docs.paperless-ngx.com/configuration/)):

```yaml
services:
  webserver:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    environment:
      - PAPERLESS_URL=https://docs.example.com
      - PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER=X-Real-IP
      # Optional, only if Paperless is reachable exclusively through Corvus:
      # - PAPERLESS_PROXY_SSL_HEADER=["HTTP_X_FORWARDED_PROTO", "https"]
      # - PAPERLESS_COOKIE_SECURE=true
```

- **`PAPERLESS_URL`** automatically populates `CSRF_TRUSTED_ORIGINS`,
  `CORS_ALLOWED_HOSTS` and `ALLOWED_HOSTS`.
- Once `PAPERLESS_URL` is set, Paperless only accepts requests for that hostname and
  loopback addresses. Opening it by its LAN IP or another hostname returns `400` unless
  you also add that host to `PAPERLESS_ALLOWED_HOSTS`.
- **`PAPERLESS_PROXY_SSL_HEADER='["HTTP_X_FORWARDED_PROTO", "https"]'`** and
  **`PAPERLESS_COOKIE_SECURE=true`** are optional. Both are safe behind Corvus because
  Corvus always sets `X-Forwarded-Proto` itself (see
  [What your service receives](../proxy/proxy-hosts.md#what-your-service-receives)),
  but enable them only when Paperless cannot be reached directly without Corvus.
- Unlike Nginx Proxy Manager setups that send `Referrer-Policy: no-referrer`, you do
  not need a custom `Referrer-Policy` workaround on Corvus: **Security headers** is
  **Off** by default, and the **Basic** / **Strict** presets send
  `Referrer-Policy: strict-origin-when-cross-origin`, which preserves the referrer on
  same-origin requests.

Restart the Paperless `webserver` container after changing these variables.

## 3. Real visitor IPs { #client-ip }

Corvus overwrites `X-Forwarded-For` with the single verified visitor IP and sets
`X-Real-IP` to the same address (see
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives)).

The [Paperless-ngx reverse proxy wiki](https://github.com/paperless-ngx/paperless-ngx/wiki/Using-a-Reverse-Proxy-with-Paperless-ngx)
notes that setting `PAPERLESS_TRUSTED_PROXIES` can cause failed sign-ins to log
*"Unable to determine IP address"* when the proxy replaces `X-Forwarded-For` instead of
appending its own address to it. Rather than trying to append to `X-Forwarded-For`:

- Set **`PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER=X-Real-IP`** so django-allauth's
  sign-in rate limiting and logs read the verified visitor IP from `X-Real-IP`.
- Remove the published `8000:8000` port from the Paperless `webserver` container so
  traffic can reach Paperless only through Corvus and nobody can spoof `X-Real-IP`
  directly.

## 4. WebSocket and uploads { #websocket-and-uploads }

- **WebSocket:** Paperless pushes upload progress and *"document added"* notifications
  over `/ws/status/`. **WebSocket support** is enabled by default for new proxy hosts
  (raising the default upstream timeout from 60 seconds to 1 hour when **Upstream
  timeout** is left empty). If you imported the host from Nginx Proxy Manager and
  WebSocket was off in NPM, edit the host and turn **WebSocket support** on. See
  [Forward target](../proxy/proxy-hosts.md#forward-target).
- **Upload size:** Corvus's default **Maximum upload size** is **100 MB** (larger than
  Paperless's own nginx example of 10 MB), which is enough for most document scans.
  Raise it under *Advanced* only if you upload very large PDFs.
- **Request body inspection:** you can leave **Request body inspection** enabled —
  Corvus does not inspect the contents of uploaded files.

## 5. What not to turn on for the whole host { #what-not-to-turn-on }

Paperless mobile apps, desktop scanners and upload scripts authenticate against the
REST API under `/api/` using an API token.

- Do not turn on **Under attack mode** or an **Access queue** for the whole host:
  non-browser clients cannot solve a browser challenge or wait in a queue (see
  [Challenge & under attack](../security/challenge.md)).
- If you want a Corvus **Login page** in front of the web UI, add `/api/` under
  **Paths without sign-in** so mobile apps and upload scripts keep working while
  Paperless's own API authentication remains in place (see
  [Paths without sign-in](../security/login-page.md#paths-without-sign-in)).

## 6. Check that it worked { #check-that-it-worked }

Test from outside your local network (for example, mobile data):

- Open `https://docs.example.com/` and sign in — it should succeed without a `403` CSRF
  error.
- Upload a PDF and confirm the progress and *"document added"* notification appear live
  without reloading the page.
- Trigger a failed sign-in and verify that your real public IP appears both in
  Paperless's logs and in Corvus's **Traffic monitor**.
