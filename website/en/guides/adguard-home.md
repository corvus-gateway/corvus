---
description: "Run AdGuard Home behind Corvus with DNS-over-HTTPS, trusted proxies, dashboard authentication and compatible security settings."
keywords: [AdGuard Home, reverse proxy, DNS-over-HTTPS, DoH, trusted_proxies, DNS filtering, login page]
---

# AdGuard Home behind Corvus

AdGuard Home provides network-wide DNS filtering and supports DNS-over-HTTPS (DoH).
Corvus can terminate HTTPS in front of AdGuard Home, protect its administration
dashboard with a login page, and forward DNS queries without requiring DNS
clients to sign in.

## 1. Add the proxy host { #add-the-proxy-host }

Put AdGuard Home on a Docker network shared with Corvus (see
[Connecting Corvus to other containers](../getting-started/first-host.md#before-you-start))
and create a proxy host.

| Field | Value |
|---|---|
| Domains | `dns.example.com` |
| Scheme | `http` |
| Host / IP | AdGuard Home container name (e.g. `adguard-home`) |
| Port | AdGuard Home's configured web port |

AdGuard Home initially listens on port `3000` for its setup wizard. After
setup, use the web port selected in the wizard, which is stored in
`http.address` in `AdGuardHome.yaml`.

In the **TLS** section, request a Let's Encrypt certificate (or select an
existing certificate) and enable **Force HTTPS**. See
[Certificates](../proxy/certificates.md).

The web port does not need to be published on the Docker host. Keeping it
accessible only through the shared Docker network prevents visitors from
bypassing Corvus through a directly published web port.

## 2. Enable DNS-over-HTTPS { #dns-over-https }

Corvus terminates the client's HTTPS connection and forwards the request to
AdGuard Home over HTTP. AdGuard Home must therefore accept DoH requests over
unencrypted HTTP on this internal connection.

Stop AdGuard Home before editing `AdGuardHome.yaml`.

For AdGuard Home v0.107.74 and later, add or update the following setting
within the existing `http` section:

```yaml
http:
  doh:
    insecure_enabled: true
```

For earlier versions supporting this feature, update the existing `tls`
section instead:

```yaml
tls:
  allow_unencrypted_doh: true
```

Restart AdGuard Home after saving the configuration. See AdGuard Home's
[encryption documentation](https://github.com/AdguardTeam/AdGuardHome/wiki/Encryption)
and [configuration reference](https://github.com/AdguardTeam/AdGuardHome/wiki/Configuration).

The public DoH endpoint is now:

```text
https://dns.example.com/dns-query
```

The connection from the DNS client to Corvus remains encrypted. Keep the
unencrypted connection between Corvus and AdGuard Home on a trusted network.

This configuration was tested with AdGuard Home v1.0.3 and Corvus v1.13.0.

## 3. Preserve the client IP { #client-ip }

Without trusted proxy configuration, AdGuard Home sees the Corvus container's
IP address instead of the visitor's IP. This prevents IP-based client
identification and filtering from working as intended.

Since AdGuard Home v0.107.0, forwarded client IP headers are trusted only
when the request comes from a configured trusted proxy.

Corvus sets `X-Real-IP` and replaces `X-Forwarded-For` with the verified
visitor IP (see [What your service receives](../proxy/proxy-hosts.md#what-your-service-receives)).

Configure AdGuard Home to trust the address from which Corvus connects.
For example, if Corvus has the address `172.21.0.2` on the shared Docker
network, update the existing `dns` section in `AdGuardHome.yaml`:

```yaml
dns:
  trusted_proxies:
    - 127.0.0.0/8
    - ::1/128
    - 172.21.0.2/32
```

Stop AdGuard Home before editing the configuration and restart it afterwards.

Replace the example address with the actual Corvus container address.
Container IP addresses may change when containers are recreated, so use a
stable address or update the configuration when necessary.

Trust only the proxy addresses you control. Do not trust arbitrary client
addresses or unnecessarily broad network ranges.

AdGuard Home's query log should now show the visitor IP visible to Corvus.
This also allows AdGuard Home to apply IP-based per-client filtering rules.
If another network component performs address translation before requests
reach Corvus, the logged address may be that component's address instead.

## 4. Protect the dashboard with the login page { #login-page }

Corvus can require authentication for the AdGuard Home dashboard while
allowing DNS clients to use `/dns-query` without a browser session.

1. Edit the AdGuard Home proxy host and open the **Protection** section.
2. Set **Require sign-in** to **Login page** and configure the authentication
   method.
3. Add `/dns-query` to **Paths without sign-in**.
4. Click **Save & deploy**.

Without this exception, unauthenticated DoH requests receive HTTP `401`
instead of a DNS response.

The exception uses a literal path prefix. It removes the login requirement,
not other security protections. See
[Paths without sign-in](../security/login-page.md#paths-without-sign-in).

DNS clients cannot complete browser challenges or wait in an interactive
access queue. Keep **Under attack mode** off and **Access queue** disabled
on the DoH host, and do not apply challenge rules to `/dns-query`.

## 5. Rate limits and exploit blocking { #limits }

A single household or network can generate many DNS requests in a short
period, particularly when multiple devices share one public IP address.

- **Rate limit policy**: start in observe mode and choose limits that
  accommodate normal DNS traffic. A restrictive policy can return HTTP `429`
  and prevent DNS resolution. Use a separate policy for the DoH host rather
  than reusing a restrictive dashboard or sign-in policy.
  **Rate limits by path** apply on top of the host-wide policy, not instead
  of it. A more generous policy for `/dns-query` cannot override a
  restrictive host-wide limit.
- **Block known exploit paths**: can remain enabled if legitimate DNS
  requests are not blocked.
- **Request body inspection**: test both GET and POST DoH requests before
  deploying blocking mode. GET requests carry a base64url-encoded DNS
  message in the `dns` query parameter, while POST requests carry a binary
  DNS message with the content type `application/dns-message`.
  Corvus processes `application/dns-message` through its generic body
  normalisation path rather than a dedicated DNS message parser.

In a local test with a restrictive rate limit, nine of ten consecutive
DoH requests received HTTP `429`. A subsequent request succeeded after
the rate limit recovered.

In testing, valid GET and POST requests for `example.org` succeeded with
exploit blocking enabled and request body inspection set to **Block**.
No inspection exception was required for these requests.

This does not guarantee that every possible DNS message will pass inspection.
If legitimate queries are blocked, inspect the request logs before changing
the protection settings.

See [Bans & rate limits](../security/bans.md#rate-limits) for rate limit
configuration.

## 6. What is not covered { #not-covered }

Plain DNS (TCP/UDP port `53`) and DNS-over-TLS (TCP port `853`) are not HTTP
protocols and cannot be forwarded through an HTTP proxy host.

Use [Streams](../proxy/streams.md) for TCP or UDP forwarding instead.
Unlike HTTP proxy hosts, ordinary stream forwarding does not carry the
visitor IP in HTTP forwarding headers. AdGuard Home therefore sees the
Corvus address with ordinary stream forwarding.

## 7. Check that it worked { #check-that-it-worked }

Configure a DNS client to use:

```text
https://dns.example.com/dns-query
```

Alternatively, use a version of curl with DoH support:

```bash
curl --doh-url https://dns.example.com/dns-query https://example.org
```

Verify that:

- The DNS lookup succeeds without signing in to Corvus.
- AdGuard Home's **Query log** records the request as DNS-over-HTTPS.
- The client address matches the visitor IP visible to Corvus, rather than
  the Corvus container address.
- IP-based per-client filtering works as expected.
- Opening `https://dns.example.com/` in a browser without an existing session
  still displays the Corvus login page.

Do not expose an unrestricted public DNS resolver unless that is intentional.
Configure appropriate client access restrictions for your deployment.
