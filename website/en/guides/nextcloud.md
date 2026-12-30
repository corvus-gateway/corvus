---
description: "How to put Nextcloud behind Corvus: shared Docker network, trusted_proxies, overwriteprotocol, upload size and timeout settings, HSTS, and protection exclusions for sync clients."
keywords: [Nextcloud, reverse proxy, trusted_proxies, overwriteprotocol, overwrite.cli.url, upload, 413, HSTS, WebDAV, CalDAV, CardDAV]
---

# Nextcloud behind Corvus

Nextcloud is the first app the [FAQ](../faq.md) names under "Who is Corvus for?".
This page walks through setting up one proxy host for it behind Corvus. The
problems people usually run into are `http://` redirects, untrusted proxy or
domain warnings, `413` errors on large uploads, and the Corvus container's
address showing up instead of the visitor's in Nextcloud's log. Each one is
covered below.

## 1. Add the proxy host { #add-the-proxy-host }

Give Nextcloud its own subdomain, for example `cloud.example.com`, and create a
proxy host for it:

| Field | Value |
|---|---|
| Scheme | `http` |
| Host / IP | the Nextcloud container name, for example `nextcloud` (or its LAN IP if it runs on another machine) |
| Port | `80` |

Corvus must share a Docker network with Nextcloud: add that network to the
`corvus` service, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Use the container name and port `80` that the Nextcloud container listens on
internally, not a published port. See
[Forward targets](../proxy/proxy-hosts.md#forward-targets) for other layouts.

Issue a Let's Encrypt certificate and turn on **Force HTTPS**: Nextcloud holds
private files, contacts and calendars. See
[Certificates](../proxy/certificates.md) if the host does not have a certificate
yet.

## 2. Tell Nextcloud to trust Corvus { #configure-nextcloud }

Corvus terminates HTTPS and connects to Nextcloud over plain HTTP, so Nextcloud
sees requests arriving from the Corvus container's address (or the gateway
server's LAN address). Corvus replaces `X-Forwarded-For` with the single
verified visitor IP and sets `X-Real-IP` and `X-Forwarded-Proto` before
forwarding; see
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).

Configure four settings so Nextcloud trusts those headers, accepts your public
domain, and generates `https://` URLs:

- `trusted_proxies`: the Docker network's subnet (for example `172.18.0.0/16`)
  or the Corvus container's own address on that network. `docker network inspect
  <network>` shows both. Do not trust the Docker gateway IP instead of the
  container's address or subnet.
- `overwriteprotocol`: `https`, so Nextcloud stops generating `http://` links
  and redirects.
- `overwrite.cli.url`: `https://cloud.example.com`, used by background jobs and
  `occ` commands.
- `trusted_domains`: include `cloud.example.com` so Nextcloud accepts requests
  for your public hostname.

### In `config/config.php`

```php
$CONFIG = array (
  // ... existing settings ...
  'trusted_domains' => array (
    0 => 'localhost',
    1 => 'cloud.example.com',
  ),
  'trusted_proxies' => array (
    0 => '172.18.0.0/16',
  ),
  'overwriteprotocol' => 'https',
  'overwrite.cli.url' => 'https://cloud.example.com',
);
```

### With the official `nextcloud` Docker image

The official image reads these environment variables (lists are
space-separated):

```yaml
services:
  nextcloud:
    image: nextcloud:apache
    environment:
      - NEXTCLOUD_TRUSTED_DOMAINS=cloud.example.com
      - TRUSTED_PROXIES=172.18.0.0/16
      - OVERWRITEPROTOCOL=https
      - OVERWRITECLIURL=https://cloud.example.com
```

Recreate the container (for example, `docker compose up -d`) after changing
`TRUSTED_PROXIES`, `OVERWRITEPROTOCOL`, or `OVERWRITECLIURL` — a plain restart
does not pick up updated environment variables. `NEXTCLOUD_TRUSTED_DOMAINS` is
only applied when Nextcloud is first installed (during automated initial
installation); on an existing install, add your domain in `config/config.php`
or run `occ` inside the container as `www-data`. Check the existing entries
first so you do not overwrite one, then add yours at the next free index:

```sh
docker compose exec --user www-data nextcloud php occ config:system:get trusted_domains
docker compose exec --user www-data nextcloud php occ config:system:set trusted_domains <next-free-index> --value=cloud.example.com
```

For all proxy options, see Nextcloud's
[reverse proxy configuration documentation](https://docs.nextcloud.com/server/latest/admin_manual/configuration_server/reverse_proxy_configuration.html)
and the
[official Nextcloud Docker image documentation](https://github.com/nextcloud/docker#using-the-image-behind-a-reverse-proxy-and-specifying-the-server-host-and-protocol).

## 3. Upload size, body inspection and timeouts { #uploads-and-timeouts }

- **Maximum upload size:** Corvus's global default is `100 MB`
  (`client_max_body_size 100m`). Larger uploads fail with `413`. On the proxy
  host, raise **Maximum upload size** or set it to `0` for no limit.
- **Request body inspection:** New hosts start in **Log only** mode, where
  bodies larger than **Inspection size limit (KiB)** (default `1024`) pass
  through uninspected. If you switch **Request body inspection** to **Block**,
  **Bodies above the limit** defaults to **Refuse** (`413`) on new hosts, so add
  `/remote.php` under **Paths that accept larger bodies** before switching. See
  [Bodies above the inspection limit](../proxy/proxy-hosts.md#bodies-above-the-inspection-limit).
- **Upstream timeout:** When **WebSocket support** is on (the default for new
  hosts) and **Upstream timeout** is empty, Corvus already waits 1 hour (`3600`
  seconds). Hosts where **WebSocket support** is off fall back to nginx's 60 s
  default — this can happen on hosts imported from Nginx Proxy Manager, which
  keeps NPM's WebSocket setting. Turn **WebSocket support** on or set an
  explicit **Upstream timeout** for large uploads. See
  [Forward target](../proxy/proxy-hosts.md#forward-target) and
  [Advanced](../proxy/proxy-hosts.md#advanced).

## 4. HSTS and security overview warnings { #hsts-and-security-warnings }

When a certificate is attached and **Force HTTPS** is on, Corvus sends:

```text
Strict-Transport-Security: max-age=31536000
```

`31536000` seconds (one year) is longer than the `15552000` seconds (six months)
Nextcloud checks for, so its HSTS check passes without adding a custom header.

If Nextcloud's administration overview still reports warnings about
`/.well-known/carddav`, `/.well-known/caldav`, or other checks, follow
Nextcloud's
[security and setup warnings documentation](https://docs.nextcloud.com/server/latest/admin_manual/configuration_server/security_setup_warnings.html).

## 5. Protection notes for sync clients { #protection-notes }

Desktop sync clients and CalDAV/CardDAV apps can produce bursts of `401` and
`404` responses (for example when retrying an expired token or probing missing
files).

- **Scanner detection:** If **Also ban suspected scanners** is on (or if you get
  possible-scanner alerts), add `cloud.example.com`, or a narrower prefix such
  as `cloud.example.com/remote.php/`, under **Hosts and paths left out of
  scanner detection**. See
  [Leave hosts or paths out of scanner detection](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection).
  If **Ban on bad behaviour immediately** is also on, add the same entry under
  **Hosts and paths left out of bad behaviour**. See
  [Leave hosts or paths out of bad behaviour](../security/bans.md#leave-hosts-or-paths-out-of-bad-behaviour).
- **Challenges and login gates:** Do not put **Under attack mode**, an
  **Access queue**, **Password protection**, or a Corvus **Login page** in
  front of the whole host. Desktop and mobile sync clients cannot pass a browser
  challenge or sign in through Corvus's login page. See
  [Challenge & under attack](../security/challenge.md) and
  [Paths without sign-in](../security/login-page.md#paths-without-sign-in). To
  restrict access to your home network, VPN or country, use a security rule
  instead: see [Common recipes](../security/rules.md#common-recipes).

## 6. Check that it worked { #check-that-it-worked }

- Open `https://cloud.example.com` and sign in: links and redirects should stay
  on `https://` without untrusted-domain warnings.
- In Nextcloud's administration overview, verify that the reverse proxy and HSTS
  warnings are gone.
- Upload a file larger than 100 MB (if you raised **Maximum upload size**) and
  confirm it finishes without a `413`.
- Connect a desktop or mobile client and verify it can sync without hitting a
  challenge or getting banned.
- Check Nextcloud's log and the Corvus **Traffic monitor**: visits should show
  your real public IP, not the Corvus container's address. Note that the
  `nextcloud:apache` image already accepts `X-Real-IP` from any private
  address, so this check alone will not catch a wrong `TRUSTED_PROXIES` value
  on that image; verify `TRUSTED_PROXIES` directly in `config/config.php` or
  the environment.
