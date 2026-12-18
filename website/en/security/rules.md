---
description: "Block, allow, log or challenge requests that match conditions you choose, or skip single checks for them, with Corvus security rules."
---

# Security rules

Security rules decide what happens to requests that match conditions you choose: block them, allow
them, only log them, ask the browser to pass a challenge, or skip single checks for them.

![Security rules](../img/security-rules.png){ .shot }

Rules are checked **top to bottom**. Evaluation stops at the first matching **Block** or **Allow**
rule; a **Log** rule records the match and continues; a **Skip checks** rule leaves out the checks
it names and continues; a **Challenge** rule shows the challenge to visitors who haven't passed one
yet. Drag a rule (or use the arrows)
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

Text conditions support *equals*, *contains*, *starts with*, *ends with* and regular expressions,
with an **Ignore case** option. Regular expressions use RE2 syntax (no backreferences or lookaround) and
may contain Unicode, such as `[가-힣]` or `\p{Han}`. A pattern with non-ASCII text, `\p` or `\P`
classes, or `\x` or octal escapes can't be checked against a value that isn't valid UTF-8, so for
that request a Block or Challenge rule acts as if the condition held, and an Allow or Log rule as
if it didn't.

### Then: action

| Action | Effect |
|---|---|
| **Block** | Refuse with a status code (`403` default, or `401`, `404`, `410`, `429`, `444` = close the connection) and the [block page](../operations/pages.md) |
| **Allow** | Let the request through and skip later rules, exploit blocking, the [under-attack challenge](challenge.md), body inspection and rate limits. **Also skip Basic auth** lets it bypass password protection and the [login page](login-page.md) too |
| **Skip checks** | Leave out only the checks you choose and go on with the next rule (see [below](#skip-checks)) |
| **Log** | Only record the match. Use it to try a new rule before you block; matches never lead to [automatic bans](bans.md) |
| **Challenge** | Show a browser challenge first. See [Challenge & under attack](challenge.md) |

### Skip checks { #skip-checks }

**Allow** turns off every check at once. When a path only needs to be spared one check, use
**Skip checks** instead and choose:

- **Challenge**: no [under-attack challenge](challenge.md) and no Challenge rules below this one.
  For API paths, webhooks and apps that call your site from scripts: they cannot solve a challenge.
- **Attack-pattern blocking**: all patterns, or some categories (`traversal`, `dotfile`, `scanner`,
  `sqli`, `xss`, `lfi`, `php-cgi`, `php-code`, `log4shell`). Matching requests are neither blocked
  nor recorded as detections, so they don't lead to [automatic bans](bans.md) either.
- **Body inspection**: all of it, or some signatures by id (for example `react2shell`). The id of a
  body detection is shown in **Rule events** as `body:<id>`.

Everything you don't choose still applies: bans, Block rules below, the other checks, rate limits and
the login page. Put the rule above the rules it should affect. A path that sends JSON a signature
mistakes for an attack, for example, needs **Body inspection → Some signatures** with that one id,
and keeps every other protection.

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

??? example "An API path under attack mode"
    Path **starts with** `/api/` → **Skip checks** → **Challenge**, at the top. The site's pages keep
    the challenge while [under attack](challenge.md); the API keeps attack-pattern blocking, body
    inspection and rate limits. Requests from scripts that do get a challenge receive a short JSON
    `403` (`{"error":"challenge_required"}`) rather than the page.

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
