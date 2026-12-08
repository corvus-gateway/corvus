---
description: "How to put Home Assistant behind Corvus: the forward target for a container, host networking, or Home Assistant OS on another machine, and the http: block with trusted_proxies that stops the 400: Bad Request error."
keywords: [Home Assistant, trusted_proxies, reverse proxy, 400 Bad Request, use_x_forwarded_for, WebSocket, companion app]
---

# Home Assistant behind Corvus

Home Assistant is one of the apps self-hosters most often put behind a reverse proxy.
This page walks through setting up one proxy host for it from start to finish. Most
people get stuck on the `http:` block in Home Assistant's `configuration.yaml`:
without it, Home Assistant answers every proxied request with `400: Bad Request` and
logs "A request from a reverse proxy was received from \<address\>, but your HTTP
integration is not set-up for reverse proxies".

## 1. Add the proxy host

Create a proxy host for your Home Assistant domain. What you put in **Forward
target** depends on how Home Assistant runs:

| Setup | Scheme | Host / IP | Port |
|---|---|---|---|
| Home Assistant in a container on a Docker network it shares with Corvus | `http` | the container name, for example `homeassistant` | `8123` |
| Home Assistant with `network_mode: host` | `http` | `127.0.0.1` | `8123` |
| Home Assistant OS on another machine | `http` | its LAN IP | `8123` |

For the container setup, Corvus must share a Docker network with Home Assistant: add
that network to the `corvus` service, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Use the container name as **Host / IP** and the port Home Assistant listens on
**inside** its container, not a published one.

For host networking, `127.0.0.1` inside the Corvus container means the Docker host,
as in [Forward targets](../proxy/proxy-hosts.md#forward-targets). Home Assistant
must listen on an address the container can reach (`0.0.0.0` or the Docker bridge).

Turn on **Force HTTPS** once the host has a certificate: Home Assistant's login
page should never travel over plain HTTP. See
[Certificates](../proxy/certificates.md) if the host has no certificate yet.

## 2. Tell Home Assistant to trust Corvus

Add an `http:` block to Home Assistant's `configuration.yaml`. It has two settings:

- `use_x_forwarded_for: true` makes Home Assistant read the visitor's address from
  the `X-Forwarded-For` header instead of the address that connected to it.
- `trusted_proxies:` lists the addresses allowed to send that header. Only Corvus
  may be in this list: anything in it can claim to be any visitor.

Which address goes in `trusted_proxies` depends on the setup:

| Setup | Address to trust |
|---|---|
| Shared Docker network | The Corvus container's address, or the shared network's subnet |
| Host networking | The Corvus container's address on its Docker network, or that network's subnet (for example `172.18.0.0/16`) |
| Another machine | The Corvus server's LAN address |

With host networking, Corvus reaches Home Assistant through its network's gateway (for example
`172.18.0.1`), but Home Assistant sees the Corvus container's own address (for example
`172.18.0.2`), so trust that address or the subnet, not the gateway.
`docker network inspect <network>` shows both.

For example, with host networking and Corvus on the `172.18.0.0/16` network:

```yaml
http:
  use_x_forwarded_for: true
  trusted_proxies:
    - 172.18.0.0/16
```

If you are not sure which address to add, look at the address in Home Assistant's
error message: that is the address the request came from, and it is the one to add.
Save the file and restart Home Assistant so it picks up the change.

Corvus replaces `X-Forwarded-For` with the single verified visitor IP and sets
`X-Real-IP` to the same address, so Home Assistant sees the real visitor, not
Corvus. See
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).
On the service side, requests arrive from the gateway server's address, so only
the gateway should be able to reach Home Assistant's port: see
[How Corvus works](../getting-started/how-it-works.md#services-on-other-servers).

## 3. WebSocket already works

**WebSocket support** is on for new hosts, so nothing extra is needed for the
frontend: `/api/websocket` works, and with no upstream timeout set, idle
connections stay open for 1 hour. See
[Forward target](../proxy/proxy-hosts.md#forward-target).

## 4. What not to turn on for the whole host

The Home Assistant companion app cannot pass a browser challenge, so do not turn on
**Under attack mode** or an **Access queue** for this host: the app would never get
in. The same applies to a **Login page** unless the app's paths are exempted: add
the paths the app uses to **Paths without sign-in**, as in
[Login page](../security/login-page.md#paths-without-sign-in).

If the host should only be reachable from home, use a security rule instead of a
challenge: [Only my home network or VPN](../security/rules.md#common-recipes)
blocks everyone outside your network, and
[Only visitors from my country](../security/rules.md#common-recipes) does the same
by country. Non-browser clients cannot pass a challenge either; see
[Challenge & under attack](../security/challenge.md).

## 5. Check that it worked

Open Home Assistant from outside your network and sign in. Then check two places:

- In Home Assistant, the login attempt shows your real public IP, not Corvus's
  address.
- In Corvus, the **Traffic monitor** shows the same real IP in the request logs.

If Home Assistant still answers `400: Bad Request`, the address in its error
message is missing from `trusted_proxies`: add it and restart Home Assistant.
