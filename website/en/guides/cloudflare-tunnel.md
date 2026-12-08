---
description: "How to run Corvus behind a Cloudflare Tunnel when the server has no public IP: point the tunnel at https://corvus:443, use DNS-01 certificates with a Cloudflare API token, and set the host to Trusted proxies so the real visitor IP survives."
keywords: [Cloudflare Tunnel, cloudflared, CGNAT, no public IP, DNS-01, trusted proxies, CF-Connecting-IP]
---

# Corvus behind a Cloudflare Tunnel

If your server has no public IP — CGNAT, a mobile connection, a network where you
cannot forward ports — a Cloudflare Tunnel gives it a public address without
opening anything on your router. `cloudflared` runs next to Corvus, dials out to
Cloudflare, and Cloudflare sends visitors down that tunnel to Corvus. Ports 80 and
443 then don't need to be forwarded on the router. Port 9443 stays local, for the
console only.

Three settings are easy to get wrong: the tunnel must point at Corvus over HTTPS,
certificates must come from DNS-01 instead of HTTP-01, and the real visitor IP
needs the **Trusted proxies** client IP mode. Each one is covered below.

## 1. Run cloudflared next to Corvus

Create the tunnel in the Cloudflare Zero Trust dashboard and copy its token. Then
add a `cloudflared` service to the same `docker-compose.yml` as Corvus, on a
network it shares with Corvus:

```yaml
services:
  corvus:
    image: 'ghcr.io/corvus-gateway/gateway:latest'
    restart: unless-stopped
    ports:
      - '9443:9443'
    volumes:
      - ./data:/data
    networks:
      - proxy

  cloudflared:
    image: 'cloudflare/cloudflared:latest'
    command: tunnel --no-autoupdate run --token <your-tunnel-token>
    restart: unless-stopped
    networks:
      - proxy

networks:
  proxy:
    external: true
```

Create the shared network once with `docker network create proxy` if it does not
exist yet, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Run `docker compose up -d`. Note that Corvus here publishes only 9443: with the
tunnel in front, nothing needs to listen on 80 or 443 on the host.

Give `cloudflared` a fixed address on the shared network, or put it on a dedicated
Docker network of its own: you will need its address in step 4, and an address that
changes on every restart is easy to get wrong. For a fixed address, create the network
with a subnet (`docker network create --subnet 172.30.0.0/24 proxy`) and set
`ipv4_address` under the cloudflared service's `networks` entry.

## 2. Point the tunnel at HTTPS, not HTTP

In the tunnel's public hostname settings, set the service to `https://corvus:443`,
not `http://corvus:80`. In the TLS settings, set the origin server name to the
public domain, so Corvus picks the right certificate.

This matters because **Force HTTPS** on a proxy host redirects any request that
reaches Corvus over plain HTTP. If the tunnel points at `http://corvus:80`, each
request is redirected to `https://`, comes back through the tunnel as HTTP again,
and loops forever. Pointing the tunnel at `https://corvus:443` breaks the loop:
the request reaches Corvus over HTTPS the first time.

## 3. Certificates with DNS-01

Let's Encrypt HTTP-01 needs port 80 reachable from the internet, and a server
that is only reachable through the tunnel does not have that. Use DNS-01 instead:
Corvus creates a TXT record with your DNS provider to prove you own the domain.
See [DNS-01](../proxy/certificates.md#dns-01).

For Cloudflare, add the API token to the certificate's DNS credentials:
`dns_cloudflare_api_token`. The token needs **Zone → DNS → Edit** and
**Zone → Read** for the zone. DNS-01 also works for wildcard certificates
(`*.example.com`).

## 4. Real visitor IP

Connections reach Corvus from the `cloudflared` container, not from Cloudflare's
published ranges, so the host's **Client IP** option **Cloudflare** does not apply:
that mode trusts `CF-Connecting-IP` only from Cloudflare's official ranges. Set
the host to **Trusted proxies** instead, and tell Corvus where the header comes
from:

1. On the **Network** page, add the `cloudflared` container's address (or the
   dedicated network's subnet) under **Trusted proxy CIDRs**.
2. Choose `CF-Connecting-IP` as **Real IP header**.

!!! warning
    A wrong trusted-proxy setting lets clients fake their IP and get around rate
    limits and bans. Only the addresses of your own proxies belong in
    **Trusted proxy CIDRs**; never add `0.0.0.0/0`.

See [Client IP](../proxy/proxy-hosts.md#client-ip) for how the three modes differ.

## 5. Check that it worked

Open one of your sites from outside your network, then look in Corvus at
**Traffic monitor** → **Request logs**: the entries should show your real public
IP, not the `cloudflared` container's address. If every visitor shows the same
IP, the host is still reading the address of whoever connected to it: go back to
step 4 and check the **Trusted proxy CIDRs** and the **Real IP header**.

## See also

- [How to secure self-hosted services exposed to the internet](secure-self-hosted.md)
  for the rest of the checklist once the tunnel is up.
- [Does Corvus work behind Cloudflare or a tunnel?](../faq.md#does-corvus-work-behind-cloudflare-or-a-tunnel)
