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
| Host, Path, Query string (raw) | Host *equals* `www.example.com` |
| Path (normalized) | Path (normalized) *starts with* `/admin`, with **Ignore case** |
| Query string (decoded) | Query string (decoded) *contains* `pearcmd` |
| Query argument, Body argument | Query argument `rest_route` *matches* `^/*batch/` |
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

### How request values are read { #request-values }

Attackers hide a match by changing how a request is written, not what it does: percent-encoding a
letter, adding `;` to the path, or moving a parameter into the request body. Pick the field that
reads the request the way your application does:

| Field | What the condition sees |
|---|---|
| **Path** | The path with percent-escapes decoded once and `.` / `..` segments resolved, as nginx routes it. |
| **Path (normalized)** | The path as Java servers (Tomcat, Jetty, Spring) and Windows servers read it: `;parameters` removed from every segment, `\` read as `/`, repeated slashes merged and `.` / `..` resolved again. `/public/..;/admin/`, `/;x/admin/` and `/x\..\admin` all start with `/admin` here. Turn on **Ignore case** to also catch `/ADMIN` on servers that ignore case. |
| **Query string (raw)** | The query string exactly as the visitor sent it, not decoded. `?rest_route=/%62atch` does not contain `batch` here. Use it only when the encoding itself is the signal. |
| **Query string (decoded)** | The whole query string percent-decoded once (`+` is a space). |
| **Query argument** | Every value of one query-string argument, decoded once. |
| **Body argument** | Every value of one argument in a form body (`application/x-www-form-urlencoded` or `multipart/form-data`; file uploads are not arguments) or a top-level member of a JSON object body. |

Argument names are read the way PHP reads them, so a rule on `rest_route` also matches `rest.route`,
`rest route`, `rest%5Froute`, `REST_ROUTE` and `rest_route[]`. Names are compared in lower case,
and `.` and spaces count as `_`. *Exists* holds when the argument is present, even with an empty
value.

When an argument appears more than once (`a=1&a=2`), applications differ in which value they use
(PHP takes the last one, many frameworks the first), so a rule never relies on one of them. In
Block, Challenge and Log rules the condition holds if it holds for **any** value: `a` *is not in*
`good` matches `a=good&a=evil`. In Allow rules it must hold for **every** value.

Form bodies are read both as the standard defines them and as PHP reads them. PHP is more lenient
(for example it accepts `application/x-www-form-urlencoded, text/plain` as a form and reads parts
after the closing multipart boundary), and an argument either reading finds counts.

A body argument is read from the same request body as the **Request body** field, up to the body
size limit of the host. A body that is not a form or JSON has no arguments, so a body-argument
condition does not match it. A body that can't be inspected completely (compressed, an unsupported
charset, malformed multipart, invalid JSON, or above the limit on a host that refuses such bodies) is
handled as for **Request body** conditions: unless an argument value already read decides it, a Block
or Challenge rule acts as if the condition held, and an Allow or Log rule as if it didn't. On a host
that lets bodies above the limit through, only the arguments in the part that was read are seen.
Pair a body-argument condition with **Query argument** in a second group to cover both places.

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
the login page. Results of bodies that could not be inspected completely (`body:regex-error`,
`body:multipart-anomaly`, `body:unreadable`, …) can never be skipped. Put the rule above the rules it
should affect.

!!! tip "Tuning that does not depend on the order"
    A Skip checks rule only acts on the rules below it, so a Challenge rule above it still fires.
    [Security exceptions](exceptions.md) skip checks wherever the rule sits, can also skip rate
    limits, the access queue and automatic-ban counting, and carry a reason, an expiry and an audit
    trail. Use them for "don't do X here" tuning; see
    [Exceptions, Skip rules and Allow](exceptions.md#exceptions-skip-allow).

!!! note "What Allow skips"
    An **Allow** rule skips every rule below it, attack-pattern blocking, body inspection, the
    under-attack challenge and rate limits (and, with **Also skip Basic auth**, Basic auth and the
    login page). It does not lift bans, Block rules above it or the access queue. Prefer an exception
    when only one check is in the way. A path that sends JSON a signature
mistakes for an attack, for example, needs **Body inspection → Some signatures** with that one id,
and keeps every other protection.

### Applies to

**All hosts**, or **Selected hosts**.

## Limits { #limits }

| Limit | Value |
|---|---|
| Rules in total | 200. Saving one more answers `409 conflict` ("at most 200 security rules"), also for a rule created from a template |
| OR groups in one rule | 10, and at least one |
| Conditions in one group | 10, and at least one |
| Values in one condition | 1000, for **is in** and **is not in**. Every other operator takes exactly one value, except **exists** and **does not exist**, which take none |
| Length of one value | 1024 bytes, on one line. Spaces around a value are removed and empty values are dropped, so at least one value has to be left |
| Length of a regular expression | 512 bytes |
| Rule name | 1 to 100 characters |
| Rule description | at most 500 characters |

For more than 1000 addresses in one condition, keep them in an [IP list](ip-lists.md) and match
the list instead: the condition then holds one entry, and the list is edited in one place.

## Common recipes

??? example "Admin area only from the office"
    1. Create an [IP list](ip-lists.md) *Office* with your office ranges.
    2. Rule *Allow office*: IP address **is in** *Office* (picked from **Add IP list**) → **Allow**.
    3. Below it, rule *Block admin*: Path (normalized) **starts with** `/admin`, with **Ignore case**
       → **Block**.

    Use **Path (normalized)** rather than **Path**: a Java or Windows backend serves `/admin` for
    `/public/..;/admin/`, `/;x/admin/` or `/Admin`, which a plain **Path** condition does not see.
    Rules created with **Path** keep working as before; edit them to switch the field.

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
