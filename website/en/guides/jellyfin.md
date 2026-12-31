---
description: "Put Jellyfin behind Corvus, configure Known proxies and WebSocket support, and keep TV and mobile clients working."
keywords: [Jellyfin, reverse proxy, Known proxies, WebSocket, streaming]
---

# Jellyfin behind Corvus

Give Jellyfin its own domain, such as `jellyfin.example.com`. A dedicated domain
avoids the base URL settings and client compatibility issues that can come with a
subpath such as `example.com/jellyfin`.

## 1. Add the proxy host { #add-the-proxy-host }

Create a proxy host for `jellyfin.example.com`. Under **Forward target**, choose
`http`, enter the Jellyfin container name (for example `jellyfin`) in **Host / IP**,
and set the port to `8096`. Attach both containers to the
[same Docker network](../getting-started/first-host.md#before-you-start). If
Jellyfin runs on another machine, use its LAN IP as the target and restrict
access to port 8096 to the Corvus server.

Get a [Let's Encrypt certificate](../proxy/certificates.md) for the domain, select
it on the host, and turn on **Force HTTPS**.

The Known proxies steps below were checked with Jellyfin 10.11.11.

## 2. Set Known proxies in Jellyfin { #set-known-proxies }

In Jellyfin, open **Dashboard → Networking → Known proxies**. Enter the address
that connects to Jellyfin:

| Setup | Address to enter |
| --- | --- |
| Shared Docker network | The Corvus container's IP on that network. Use a stable address so recreating the container does not break the setting. |
| Jellyfin on another machine | The Corvus server's LAN IP, or the source IP Jellyfin actually sees if the route uses source NAT. |

A CIDR range is accepted. Prefer the single IP so only Corvus can supply trusted
forwarded headers. Save and restart Jellyfin so the forwarding settings take
effect. See [Jellyfin's reverse proxy guide](https://jellyfin.org/docs/general/post-install/networking/reverse-proxy/).

Corvus [sets the forwarded headers](../proxy/proxy-hosts.md#what-your-service-receives)
before sending the request. Without a matching proxy entry, Jellyfin ignores
those headers and sees Corvus's address. If that address counts as local, remote
access settings and remote bitrate limits may no longer apply to internet clients.

## 3. Keep WebSocket support on { #websocket }

Jellyfin's web client uses WebSocket for live updates, remote control and SyncPlay.
**WebSocket support** is on for new hosts. The idle upstream timeout is one hour
unless you set a different timeout. Corvus preserves the WebSocket setting on hosts
imported from Nginx Proxy Manager, so check it on an imported host.

## 4. Let TV and phone apps sign in to Jellyfin { #native-clients }

Leave **Under attack mode**, **Login page**, **Password protection** and **Access
queue** off for this host. TV, mobile and desktop clients expect Jellyfin's API and
sign-in. They cannot complete Corvus's browser challenge or login flow, and
Corvus's HTTP Basic authentication can keep them from reaching Jellyfin.

If the host is private, use a
[security rule](../security/rules.md#common-recipes) such as **Only my home network
or VPN**. Country filtering is another option when you want a geographic
restriction. Jellyfin still handles account sign-in.

## 5. Check bans and rate limits against your library { #bans-and-rate-limits }

Open a poster-heavy library page and check its `4xx` responses in the **Traffic
monitor**. Missing artwork can return `404`. Two optional ban settings count these
responses separately:

- **Also ban suspected scanners** defaults to a threshold of 200 `4xx` responses.
  If normal library use trips it, add `jellyfin.example.com` under
  [Hosts and paths left out of scanner detection](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection).
- **Ban on bad behaviour immediately** counts `404` by default and triggers at 10
  matching responses in 60 seconds per IP and site. Scanner exclusions do not
  change this count. Use the separate
  [Hosts and paths left out of bad behaviour](../security/bans.md#leave-hosts-or-paths-out-of-bad-behaviour)
  setting, or tune **Status codes** and the threshold if appropriate for all hosts.

If you attach a **Rate limit policy**, start in
[Observe mode](../security/bans.md#rate-limits). The form starts at 10 requests
per second with a burst of 20, which a poster grid can exceed.

## 6. Treat container logs as sensitive { #query-string-privacy }

Some Jellyfin clients put an API key in the query string. Corvus request logs
retain only the three supported UTM values from the query. See the
[Traffic monitor privacy note](../operations/traffic.md#traffic-sources-referrer-and-utm) for the separate
warning about nginx container logs.

## 7. Check that it worked { #check-that-it-worked }

1. Switch a phone to mobile data. Connect the Jellyfin app to
   `https://jellyfin.example.com`, sign in, open a library and play an item.
2. Check the active device or the login event in Jellyfin's dashboard. It should
   show the client's public IP. The same request in Corvus's **Traffic monitor**
   should show that address.
3. If Corvus shows the real address but Jellyfin shows the proxy, check the
   source IP in **Known proxies**, save any correction and restart Jellyfin.
   If both show an upstream proxy, check
   [Corvus's client IP settings](../proxy/proxy-hosts.md#client-ip).
