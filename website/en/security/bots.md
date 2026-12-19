---
description: "Let Googlebot, Bingbot and uptime monitors through under attack mode, and challenge or block clients that only pretend to be them, using the networks the operators publish."
---

# Verified bots

Search engine crawlers and uptime monitors can't solve a [challenge](challenge.md). Without help,
**under attack mode** answers them with a challenge page they can't pass: pages drop out of search
results and monitors raise alarms. At the same time, anyone can put `Googlebot` in a User-Agent, so
the User-Agent alone proves nothing.

Corvus checks both: a request is from a **verified bot** when its User-Agent names a bot of the list
below **and** it comes from the networks that bot's operator publishes. The client's address comes
from the TCP connection (or your [trusted proxies](../proxy/proxy-hosts.md)), so it cannot be faked
the way a header can.

## The list

| Bot | Kind | User-Agent contains | Networks published by |
|---|---|---|---|
| Googlebot (also Storebot, Inspection Tool, GoogleOther) | Search engine | `Googlebot`, `Storebot-Google`, `Google-InspectionTool`, `GoogleOther` | Google |
| Bingbot | Search engine | `bingbot` | Microsoft |
| Applebot | Search engine | `Applebot` | Apple |
| DuckDuckBot | Search engine | `DuckDuckBot` | DuckDuckGo |
| UptimeRobot | Monitoring | `UptimeRobot/` | UptimeRobot |
| Pingdom | Monitoring | `Pingdom.com_bot` | Pingdom |

**Security → Security rules → Verified bots** shows the list with the number of networks of each
bot and the date of the list.

### Where the networks come from

The networks are part of each Corvus release: Corvus does **not** download them, so the feature adds
no outgoing connections. When a release is prepared the list is rebuilt from the operators'
published files, and a weekly check in the Corvus project reports when they have changed.

A list older than **30 days** is treated as out of date: requests from outside the networks are then
no longer treated as fake (they are *unknown*), and the card asks you to update Corvus. Verified
bots keep passing.

## Under attack mode

**Protection → Under attack mode → Let verified search engines and monitors through** is on by
default. Verified bots then skip the under-attack challenge, and nothing else: security rules
(including Challenge rules), attack patterns, body inspection, rate limits, IP bans and the access
queue still apply to them. Turn it off if you want even verified bots challenged.

Requests that claim a bot but come from elsewhere get the challenge like any other visitor.

## Fake search engines and monitors

**Protection → Search engines and monitors → Fake search engines and monitors** decides what
happens to a request that uses a bot's User-Agent from outside its networks, whether or not under
attack mode is on:

| Setting | What happens |
|---|---|
| **Off** (default) | Nothing special |
| **Log only** | Let through; recorded as a *Fake bot* traffic event |
| **Challenge** | The challenge of under attack mode (with its settings), so a person using a crawler's User-Agent can still get in |
| **Block** | `403`; counts toward [automatic bans](bans.md#automatic-bans) and security alerts like a block rule |

It runs after the attack-pattern checks and before the under-attack challenge. Requests an allow
rule matched are not checked.

!!! warning "Block and new networks"
    Operators add networks now and then. Until a Corvus release carries them, a real crawler from a
    new network looks fake. **Challenge** is the safer choice; for **Block**, turn on the reverse
    DNS check below.

### Your own SEO crawler

Site audit tools (Screaming Frog and similar) often send a Googlebot User-Agent from your own
address. To keep them from being treated as fake, add a [security exception](exceptions.md) for your
address that skips **Fake search engine and monitor handling** (`bot`).

## Confirm crawlers with reverse DNS

**Security → Security rules → Verified bots → Confirm crawlers with reverse DNS** (off by default)
checks a search engine request from outside the published networks once more: the address's
reverse DNS name must end in the operator's domain (`googlebot.com`, `search.msn.com`,
`applebot.apple.com`) and that name must resolve back to the address. This finds real crawlers on
networks newer than the list. It applies to Googlebot, Bingbot and Applebot; the others have no
such names.

- It uses the gateway's DNS resolver (`CORVUS_RESOLVER`, see
  [configuration](../reference/configuration.md)), which must be an IP address. The card says when
  it isn't. Use a resolver on the same host or local network (the default, Docker's own, is):
  answers from a resolver across the internet are easier to forge.
- It is off by default because it makes DNS queries that a client can trigger, toward name servers
  the client may control.
- The check can only confirm a crawler, never excuse a fake one: when it gets no clear answer (a
  name server that times out or fails, which the owner of the address controls) or a limit below
  is reached, the request is judged by the list alone, as with the check off.
- The checks are limited per node: 20 new lookups per second, 4 at once from one network (IPv4
  /24, IPv6 /48), 32 at a time, one per client every 5 minutes, 2 seconds per query. Results are
  kept per client (an IPv4 address, an IPv6 /64) for 24 hours (verified), 6 hours (fake) or
  5 minutes (no answer).
- While a check runs, a host under attack answers the crawler `503` with `Retry-After: 120`;
  crawlers come back. Without under attack mode the request goes on, and the next requests of
  that client get the result.

## In the logs

The request log shows the verdict as **Bot** (`v:googlebot` verified, `f:` fake, `u:` unknown, `p:`
checking). Traffic events: *Verified bot let through*, *Fake bot*, *Fake bot blocked* and *Bot check
running*. The access log record has the verdict as its last field.

## Limits

- **Shared clouds.** DuckDuckBot, UptimeRobot and Pingdom publish single addresses at cloud
  providers. If such an address is handed to someone else before the list is updated, that client
  could pass as the bot. A verified bot only skips the under-attack challenge, so the risk is
  limited to that.
- **Monitors anyone can set up.** Anyone with an UptimeRobot or Pingdom account can point a
  monitor at any address, including your site. Its requests come from the monitor's own networks,
  so they are verified and skip the under-attack challenge (each monitor sends a few requests a
  minute). Challenge rules still apply to verified bots: to keep expensive pages challenged under
  attack, add a Challenge rule for them, or turn **Let verified search engines and monitors
  through** off.
- Only bots that publish their networks are in the list. Bots that can only be confirmed by
  reverse DNS (Yandex, Baidu), AI crawlers and rule conditions on bots are planned for a later
  version.
