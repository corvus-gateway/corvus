---
description: "Get notified in Slack, Discord, Teams, Telegram, Mattermost or a webhook when Corvus detects attacks, latency, traffic spikes or certificate problems."
---

# Alerts

Corvus watches for problems and attacks and notifies your team chat.

![Alerts](../img/alerts.png){ .shot }

## 1. Add a channel

Open **Alerts → Channels → Add channel** and pick the type:

| Type | What you need |
|---|---|
| Slack | Slack app → enable *Incoming Webhooks* → pick a channel → copy the Webhook URL |
| Mattermost | *Integrations* → add an *Incoming Webhook* → copy the URL |
| Discord | Channel settings → *Integrations* → *Webhooks* → *New Webhook* → copy the URL |
| Microsoft Teams | Channel → *Workflows* → "Post to a channel when a webhook request is received" → copy the URL |
| Telegram | Bot token from @BotFather, and the `chat_id` of the chat you invited the bot to |
| Webhook | Any URL that accepts JSON `POST`. With a secret, requests carry an HMAC signature (`X-Corvus-Signature`) |

Choose the **Minimum severity** and, if you like, only some rules under **Rules to receive**. Leave it
empty to receive alerts from every rule. Click **Send test** to check the connection.

Alerts are sent directly to the destination (proxy environment variables such as `HTTPS_PROXY` are
not used). Destinations on the Corvus host itself (loopback, link-local such as cloud metadata) are
refused; private network addresses are allowed for self-hosted Mattermost and similar.

## 2. Detection rules

**Detection rules** lists what Corvus watches. Each rule can be turned off and has its own
threshold.

| Rule | Fires when | Default |
|---|---|---|
| 5xx error rate | A host's share of 5xx responses exceeds the threshold | `critical` · 5 % over 5 min, at least 50 requests |
| Latency (p95) | A host's p95 response time exceeds the threshold | `warning` · 2000 ms over 5 min, at least 50 requests |
| Traffic spike | Requests per second jump to a multiple of the 1-hour average | `warning` · 5× the 1-hour average (current rate = last 10 s), at least 20 requests per second (starts 15 min after the control plane starts) |
| Rate-limit surge | Many requests of a host are rate-limited | `warning` · 100 rate-limited requests in 5 min |
| Exploit attempts | Many attack patterns are detected or blocked on a host | `warning` · 20 in 5 min |
| Security events | Many security-rule and body-inspection detections on a host | `warning` · 20 in 5 min |
| Repeated attack source | One IP triggers detections again and again, failed sign-ins on login pages included (the alert shows the IP; **Ban for 24 h** is one click) | `warning` · 10 from one IP in 10 min |
| Possible scanner | One IP gets many 4xx responses in a short time | `warning` · 100 4xx responses from one IP in 5 min, when they are at least half of its requests |
| Access queue backlog | The number of waiting visitors reaches the threshold | `info` · 1 waiting visitor |
| Cache DB disconnected | The access-queue store can't be reached | `critical` · no threshold |
| Certificate expiring / issuance failed | A certificate expires soon or its renewal failed | `warning` · 14 days before expiry / while renewal keeps failing |
| Deployment failed | The gateway rejected a configuration | `warning` · on each failure |
| Admin login failures | Many failed sign-ins to the console | `warning` · 10 failed sign-ins (MFA included) in 10 min |
| Under attack | [Under attack mode](../security/challenge.md) turned on or off automatically | `warning` · on each switch |

All rules are on by default. Thresholds and windows can be changed per rule: a window must be
between 60 seconds and 24 hours (86400 s), and values can't be negative.

**Global settings**: how often to repeat while a problem persists (default 15 min, from 1 min to
24 h), whether to send a message when it clears (on by default), the alert language (`en` or
`ko`, default `en`), and the **Console URL** used for links in messages (empty by default; an
`http(s)` address).

## History

**History** keeps every alert with its state (*Firing*, *Resolved*) and delivery result. Search it
by title, message, rule or channel. Active alerts are also shown at the top of the dashboard; hover
over a time there to see the exact date and time.

A failed delivery is retried twice (after 5 and 30 seconds; a `429` response's `Retry-After` is
followed, up to 2 minutes). Other `4xx` answers, such as a wrong URL or token, are not retried. If
no channel received a firing alert, it is sent again while it is still firing: 2 minutes after the
failed delivery, or later if the service asked for that with `Retry-After`. The history shows the
first failed delivery and the one that gets through, not every retry.

A failed delivery shows only the HTTP status (for example `HTTP 404`) or the connection error with
the destination's host name. The path of the webhook URL, which holds its secret, and the response
body of the receiving service are never shown.
