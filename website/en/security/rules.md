---
description: "Block, allow, log or challenge requests that match conditions you choose with Corvus security rules."
---

# Security rules

Security rules decide what happens to requests that match conditions you choose: block them, allow
them, only log them, or ask the browser to pass a challenge.

![Security rules](../img/security-rules.png){ .shot }

Rules are checked **top to bottom**. Evaluation stops at the first matching **Block** or **Allow**
rule; a **Log** rule records the match and continues; a **Challenge** rule shows the challenge to
visitors who haven't passed one yet. Drag a rule (or use the arrows)
to change the order. If no rule matches, the request passes.

## Create a rule

Click **Add rule**.

![Rule form](../img/security-rule-form.png){ .shot .panel }

### When: conditions

All conditions in a group must match (**and**); any one group may match (**or**).

| Field | Example |
|---|---|
| IP address | `203.0.113.0/24`, or an [IP list](ip-lists.md) (lists from a URL may hold [millions of entries](ip-lists.md#large-blocklists)) |
| Country | `CN`, `RU` (uses the [country database](#country-database)) |
| Host, Path, Query string | Path *starts with* `/admin` |
| Method | `POST` |
| Request header, Referer, User-Agent | User-Agent *contains* `curl` |
| User-Agent list | a [User-Agent list](ip-lists.md#user-agent-lists) such as bad bots |
| Request body | body *contains* a string (needs body inspection on the host) |
| Request body inspection state | **is in** `too_large` (above the host's inspection limit), `uninspectable` (compressed, unreadable, an unsupported charset, malformed multipart, invalid JSON), `complete` or `none` (no body) |

Text conditions support *equals*, *contains*, *starts with*, *ends with* and regular expressions,
with an **Ignore case** option. Regular expressions use RE2 syntax (no backreferences or lookaround) and
may contain Unicode, such as `[가-힣]` or `\p{Han}`. A pattern with non-ASCII text, `\p` or `\P`
classes, or `\x` or octal escapes can't be checked against a value that isn't valid UTF-8, so for
that request a Block or Challenge rule acts as if the condition held, and an Allow or Log rule as
if it didn't.

**Request body** conditions follow the same rule when the body can't be inspected completely
(compressed, an unsupported charset, malformed multipart, invalid JSON, or above the inspection limit
on a host that refuses such bodies): unless the part that was read already decides it, a Block or
Challenge rule acts as if the condition held, and an Allow or Log rule as if it didn't. On a host that
lets bodies above the limit through, a body condition only sees what was read (nothing when the body
was announced larger than the limit).

### Then: action

| Action | Effect |
|---|---|
| **Block** | Refuse with a status code (`403` default, or `401`, `404`, `410`, `429`, `444` = close the connection) and the [block page](../operations/pages.md) |
| **Allow** | Let the request through and skip later rules, exploit blocking and rate limits. **Also skip Basic auth** lets it bypass password protection and the [login page](login-page.md) too |
| **Log** | Only record the match. Use it to try a new rule before you block; matches never lead to [automatic bans](bans.md) |
| **Challenge** | Show a browser challenge first. See [Challenge & under attack](challenge.md) |

### Applies to

**All hosts**, or **Selected hosts**.

## Common recipes

??? example "Admin area only from the office"
    1. Create an [IP list](ip-lists.md) *Office* with your office ranges.
    2. Rule *Allow office*: IP address **is in** *Office* (picked from **Add IP list**) → **Allow**.
    3. Below it, rule *Block admin*: Path **starts with** `/admin` → **Block**.

??? example "Block a country"
    Country **is in** `XX` → **Block** (status `403`). Start with **Log** for a day and look at
    *Rule events* to see who would be blocked.

??? example "Slow down bots on the login page"
    Path **starts with** `/login` → **Challenge** (JavaScript). Real browsers pass in a second; simple
    bots don't.

??? example "Let monitoring through"
    IP address **is in** `198.51.100.10` → **Allow**, at the top, so health checks are never challenged or
    rate-limited.

??? example "Only my home network or VPN"
    IP address **is not in** `192.168.0.0/16`, `10.0.0.0/8` (or your own ranges, or an
    [IP list](ip-lists.md)) → **Block**, with **Applies to → Selected hosts**.

    - Let's Encrypt HTTP-01 validation keeps working, because rules never block certificate
      validation paths.
    - Check in the [Traffic monitor](../operations/traffic.md) which address Corvus actually sees
      for a visitor on your network. With NAT loopback, IPv6, or Docker's userland proxy, it may
      not be the LAN address you expect. In the Docker proxy case, allowing the Docker range would
      let everyone in (see the
      [Docker gateway warning](../proxy/proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol)).
    - A host behind Cloudflare or another proxy needs the right
      [Client IP](../proxy/proxy-hosts.md#client-ip) setting first.

??? example "Only visitors from my country"
    Country **is not in** `XX` → **Block**. Start with **Log**, as in *Block a country*, to verify
    who would be blocked.

## Check what a rule does

**Rule events** (tab on the same page) lists every request a rule matched, newest first, with IP,
country, host and path. Start new rules as **Log**, check the events, then switch to **Block**.

## Country database { #country-database }

Country conditions need to know which country an IP address belongs to. Corvus does not ship this
data. It downloads the free [DB-IP](https://db-ip.com) *IP to Country Lite* database (licensed
CC BY 4.0) when it starts, if the database is missing or more than a month old, and checks again
every day. To download from a mirror instead, set
[`CORVUS_GEOIP_URL`](../reference/configuration.md); to turn the downloads off, set
[`CORVUS_GEOIP`](../reference/configuration.md) to `off`.

The **Country database** card below the list of rules shows the status, when the database was last
updated, the number of IP ranges, the source and the last update error. Administrators can press
**Update now** to download it again right away.

While the database is unavailable, country conditions never match, so they cannot block a visitor
by mistake. This is the case on a server without internet access, or before the first download has
finished. When an enabled rule uses a country condition and the database is unavailable, a warning
appears at the top of the page. Press **Update now**, or point `CORVUS_GEOIP_URL` at a mirror the
server can reach. The conditions start to match as soon as the database is ready.
