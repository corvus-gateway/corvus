---
description: "Corvus automatically bans IPs that keep attacking and limits request rates. Manual bans and unbans, exempt networks and rate-limit settings."
---

# Bans & rate limits

## IP bans

Corvus bans IPs that keep attacking, for a limited time, without you doing anything. You can also
ban and unban by hand. Bans apply to all proxy and redirection hosts, not to the admin console.

![IP bans](../img/bans.png){ .shot }

### Automatic bans

| Setting | Default | Meaning |
|---|---|---|
| **Enable automatic bans** | On | Ban IPs whose detections (attack patterns and body inspection, also in log-only mode, security rules that block, and failed sign-ins on a [login page](login-page.md)) exceed the threshold. Matches of rules in **Log** mode never count |
| **Detections** within **minutes** | 20 in 10 min | The threshold |
| **First ban** | 15 min | Each repeat offense doubles the duration … |
| **Longest ban** | 7 days | … up to this (at most 30 days) |
| **Permanent ban from offense** | 0 (never) | Ban permanently from the N-th offense |
| **Also ban suspected scanners** | Off | Also ban IPs that get many 4xx responses in a short time (path scanning) |
| **Ban on bad behaviour immediately** | Off | The gateway counts error responses (e.g. 404) per IP **and site** and bans as soon as the threshold is reached, without waiting for the next check |
| **Exempt networks** | – | IPs/CIDRs that are never banned automatically: office, monitoring, your own servers |

An automatic ban covers an IPv4 address, or for IPv6 the client's whole `/64` network (shown as
for example `2001:db8:1:2::/64`). An IPv6 device can switch between many addresses of its `/64`, so
banning one address would not stop it. Detections from all addresses of a `/64` count together.
An exempt address or network inside a `/64` keeps that whole `/64` from being banned automatically.

!!! warning "Shared IPs"
    Where many people share one public IP (company or mobile carrier NAT), they can be banned
    together. Don't set thresholds too low, and add known shared networks to **Exempt networks**.

### Manual bans

**Ban IP** bans an address for 15 minutes up to **Until removed**. In the list, **Unban** lifts a ban
and **Make permanent** keeps it forever. From an [alert](../operations/alerts.md) about a repeated
attack source you can ban the IP for 24 hours with one click. Search the list by part of an IP
address or reason, and copy an address with the button next to it.

Bans don't apply to the admin console (port 9443). To limit who can reach the console, use
**Network → Admin console allowed networks** (see [Users & sign-in](../operations/users.md#protect-the-console)).

## Rate limits

A rate limit policy caps how fast one IP may send requests to a host. Create policies on the
**Rate limits** page and attach one in the proxy host form (**Protection → Rate limit policy**).
Click the **Name**, **Requests / s** or **Hosts** header to sort the list. Read-only users can open
a policy to see its settings.
As with bans, an IPv6 client counts by its whole `/64` network: all addresses of a `/64` share one
budget.

| Setting | Default | Meaning |
|---|---|---|
| **Requests / s** | `10` | Average allowed rate per IP (`1–100000`) |
| **Burst** | `20` | Extra requests allowed in a short spike (`0–100000`) |
| **Concurrent connections per IP** | `0` | Simultaneous connections per IP (`0–100000`; `0` = no limit). Exceeding it answers with the same status code |
| **Status when limited** | `429` | Response code for limited requests: `429`, `503` or `403` |
| **Observe mode** | Off | Nothing is blocked; would-be blocks are recorded in the traffic monitor |
| **Exempt ranges** | — | CIDRs that are never limited |
| **Enabled** | On | A disabled policy limits nothing, even on hosts it is attached to |

**Burst** lets a client send requests above the average rate immediately, without queuing, up to the
burst size (nginx `burst=… nodelay`); requests beyond the burst are refused right away. With burst
set to `0`, every request arriving faster than the rate is refused immediately.

Budgets are counted **per client and per host**: attaching one policy to several proxy hosts gives
each host its own budget rather than sharing a single bucket across them. Requests matched by an
**Allow** rule in [security rules](rules.md) are not rate limited.

!!! tip
    Start a new policy in **Observe mode**, watch the *Traffic monitor* for a few days, then turn
    enforcement on.
