---
description: "Make browsers prove they are real before they reach your site, with no CAPTCHA provider, and turn on under attack mode when an attack hits."
---

# Challenge & under attack mode

A **challenge** asks the browser to prove it is a real browser before it reaches your site. It needs
no third-party service (no CAPTCHA provider) and stores nothing on the server.

## Challenge types

| Type | What the browser does | Stops |
|---|---|---|
| **JavaScript (proof of work)** | Solves a small computation, usually within a second or a few | Clients that don't run JavaScript or don't keep cookies |
| **Cookie check** | Accepts a cookie and sends a form back | Simple scripts and HTTP clients |

!!! note "A filter, not a cost barrier"
    The JavaScript challenge sorts out clients that don't run JavaScript or don't keep cookies. It
    does not make requests expensive for a determined attacker: at the default 16 bits a solver
    written for the purpose needs a few milliseconds, and a pass has no request limit until it
    expires. Raising the bits slows down phones long before it slows down bots. Rate limits and
    automatic bans are what limit how much one client can send.

Visitors who pass get a signed cookie bound to their IP address (optionally also their browser)
and are not challenged again until it expires (**Pass valid for**, default 24 hours for rules).
For IPv6 the cookie is bound to the visitor's /64 network, because devices change their temporary
IPv6 address within it regularly. A visitor whose IP address changes (for example from Wi-Fi to
mobile data) is challenged again.

!!! warning "Non-browser clients can't pass"
    API clients, mobile apps, feed readers, monitoring and search engine crawlers can't solve a
    challenge. Under attack mode lets [verified search engines and monitors](bots.md) through by
    default. For the others, put a [**Skip checks → Challenge**](rules.md#skip-checks) rule for
    their paths above the challenge (they keep every other protection), or limit the challenge to the paths people
    use in a browser. **Allow** works too, but also turns off attack-pattern blocking, body
    inspection and rate limits for them.

Only page loads get the challenge page. Requests a page makes from scripts (`fetch`, XHR), CORS
preflight requests (`OPTIONS`) and clients that don't ask for HTML get a short JSON answer with the
same `403` status instead:

```json
{"error":"challenge_required","message":"Open this page in a browser to continue"}
```

A request counts as a page load when the browser marks it as a navigation (`Sec-Fetch-Mode:
navigate`), or, from clients that don't send that header, when it accepts `text/html` and isn't
marked as XHR. Scripts can recognise the answer by the JSON body or the `X-Corvus-Challenge`
response header and reload the page, which shows the challenge. (Earlier versions sent the
challenge page to every request; the status code is the same.)

### Limits per client

Challenge pages are answered before [rate limits](bans.md#rate-limits) run, so they have a limit of
their own: one client (an IPv4 address or an IPv6 /64) gets at most 100 challenge pages at once and
5 per second after that, across all hosts. Beyond that it gets a short `429 Too many requests`
instead of the page. Clients that keep getting challenge pages without solving them count toward
[bad behaviour](bans.md#automatic-bans): every fifth unsolved challenge page counts as one `403`
response, and solving a challenge starts the count again. The JSON answers for scripts and CORS
preflights are not counted, because browsers send them without the pass cookie. IPs in the
automatic-ban exemptions have no limit.

## Challenge with a rule

Create a [security rule](rules.md) with the action **Challenge**, e.g. for `/login` or for a country
that sends a lot of abuse. Block rules still apply to visitors who passed.

## Under attack mode

Under attack mode challenges **every visitor of a host**. Set it in the proxy host form under
**Protection → Under attack mode**.

![Under attack mode in the proxy host form](../img/proxy-host-protection.png){ .shot .panel }

| Mode | Behaviour |
|---|---|
| **Off** | No host-wide challenge (default) |
| **Always on** | Every request without a pass gets the challenge. Turn it on while you are under attack |
| **Automatic** | Turns on by itself when requests per second or the share of blocked clients goes above a threshold, and off again once traffic has stayed below for the activation period |

Automatic mode settings:

| Setting | Default |
|---|---|
| Requests per second | 200 |
| Blocked share | 50 % (0 = not used) |
| Window | 30 seconds |
| Stay on for | 15 minutes, extended while still above a threshold |

The blocked share counts **clients**, not requests: the share of distinct clients (an IPv4
address, or an IPv6 /48 network) that had at least one request blocked or rate-limited in the window. A
client counts once however many requests it sends, so a few addresses sending exploit probes
cannot switch a quiet host into the mode. The share is only judged when at least 20 clients were
blocked and the window has at least 50 requests; to turn the mode on, the window must also have
at least twice the host's normal traffic (its average over the rest of the last hour).

Requests from banned clients never count. While the mode is on, neither do requests from clients
without a pass: the challenge already holds them off, so their blocked requests cannot keep the
mode on. It stays on while clients that passed the challenge are still blocked, or while the
request rate stays above its threshold.

!!! note "Before you upgrade"
    Earlier versions counted requests for the blocked share. Hosts in automatic mode now turn
    on from the blocked share only when many clients are blocked, so a small flood from a few addresses no
    longer turns it on. The requests-per-second threshold works as before.

When it turns on or off you get an [alert](../operations/alerts.md), and the dashboard shows a
banner. **Deactivate now** ends an automatic activation early.

Never challenged: requests an allow rule matched, requests a
[Skip checks → Challenge](rules.md#skip-checks) rule matched, certificate validation, IPs in
the automatic-ban exemptions, and [verified search engines and monitors](bots.md) (unless **Let
verified search engines and monitors through** is turned off).

### Share the pass between hosts

By default a pass is valid only on the host where the visitor solved the challenge, so a site
spread over `www.example.com`, `shop.example.com` and `api.example.com` challenges a visitor once
on each. To share it, enter the parent domain (`example.com`) in **Share the pass with sibling
hosts** on every one of these hosts. The pass is then set as a cookie for `example.com` and
accepted by all hosts with the same setting; it stays bound to the visitor's IP address (and
browser, if chosen) as before. The parent domain must contain every name of the host. Hosts
without the setting ignore the shared cookie, and passes from Challenge rules stay per host.

Use the same challenge settings on these hosts: a pass lasts as long as the host that issued it
says, and a pass from an easier challenge (a cookie check, or fewer bits) does not satisfy a
harder one, so the visitor is challenged again there.
