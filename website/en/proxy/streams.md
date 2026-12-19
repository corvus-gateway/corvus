---
description: "Forward TCP and UDP ports for services that don't speak HTTP, such as databases, SSH, MQTT, VPNs and game servers, with Corvus streams."
---

# Streams (TCP/UDP)

Streams forward a TCP and/or UDP port to another host, for services that don't speak HTTP:
databases, SSH, MQTT, VPNs, game servers.

![Streams](../img/streams.png){ .shot }

Click **Add stream** and set:

![Stream form](../img/stream-form.png){ .shot .panel }

| Field | Meaning |
|---|---|
| **Incoming port** | The port Corvus listens on |
| **Protocol** | TCP, UDP or both |
| **Forward to** | Host / IP and port of the service (same [forward targets](proxy-hosts.md#forward-targets) as proxy hosts) |
| **Certificate** | Optional, TCP only: Corvus terminates TLS and forwards plain TCP. The TCP port opens once the certificate is issued |
| **Notes** | Optional, for people only ([as for proxy hosts](proxy-hosts.md#notes)) |
| **PROXY protocol** | Optional, TCP only: accept it from a tunnel and/or send it to the service ([below](#proxy-protocol)) |
| **Apply IP bans** | On: connections from [banned addresses](../security/bans.md) are refused ([below](#ip-bans)) |

## Publish the port

With the default bridge network, Docker only passes the ports listed in `docker-compose.yml`.
Add every stream port there and apply it with `docker compose up -d`:

```yaml hl_lines="6 7"
    ports:
      - '80:80'
      - '443:443'
      - '9443:9443'
      - '5432:5432'       # stream: PostgreSQL (TCP)
      - '1194:1194/udp'   # stream: OpenVPN (UDP)
```

With `network_mode: host` nothing else is needed.

## PROXY protocol

A stream passes the connection through without reading it, so the service sees Corvus's address,
and behind a TCP tunnel Corvus itself sees only the tunnel's address. The
[PROXY protocol](https://www.haproxy.org/download/2.9/doc/proxy-protocol.txt) carries the
visitor's address in a header at the start of the connection. Each stream has two switches for it
(TCP only: they are hidden for UDP-only streams, and with **TCP + UDP** they apply to the TCP
listener only; UDP is unchanged):

| Switch | What it does |
|---|---|
| **Accept PROXY protocol** | Every connection on the port must start with a PROXY protocol header (v1 or v2) from a tunnel or load balancer (FRP, HAProxy, a cloud load balancer). Corvus takes the visitor's address from it on connections from the **Trusted PROXY protocol sources** |
| **Send PROXY protocol to the backend** | Corvus sends the visitor's address to the service in a PROXY protocol (v1) header. The service must expect it, otherwise connections fail |

**Accept** needs at least one address in **Trusted PROXY protocol sources**, in the **PROXY protocol**
card on the **Network** page (the same list as for the [HTTP/HTTPS PROXY protocol ports](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol);
see there which address to trust). The stream form warns while the list is empty and links to the
card. The **Accept PROXY protocol** switch in that card is not needed: it only adds the HTTP/HTTPS
ports. While a stream accepts the PROXY protocol, the trusted list can't be emptied. Connections from other addresses must still send the header, but keep their
own address. A port that accepts the PROXY protocol refuses connections without the header, so use
a separate stream (port) for direct clients.

Accepting alone strips the header and passes the connection on; the service still sees Corvus's
address. To pass the visitor's address on, turn on **Send** too, for a service that understands the
PROXY protocol: Postfix (`postscreen_upstream_proxy_protocol = haproxy` or
`smtpd_upstream_proxy_protocol = haproxy`), Dovecot (`haproxy = yes` on the listener plus
`haproxy_trusted_networks`), HAProxy (`accept-proxy`), nginx (`listen … proxy_protocol`), and
many others. Trust only Corvus's address there.

With a TLS certificate on the stream, the header comes before the TLS handshake (as tunnels send
it) and is sent to the service before the decrypted data.

=== "FRP"

    `frpc.toml` next to Corvus (frp 0.52 or later), for a stream on port 2525 that forwards to a
    mail server with **Accept** and **Send** on:

    ```toml
    [[proxies]]
    name = "corvus-smtp"
    type = "tcp"
    localIP = "127.0.0.1"      # the Corvus host (or the Corvus container's name)
    localPort = 2525           # the stream's incoming port
    remotePort = 25
    transport.proxyProtocolVersion = "v2"
    ```

=== "HAProxy"

    ```
    frontend smtp_in
        mode tcp
        bind :25
        default_backend corvus_smtp

    backend corvus_smtp
        mode tcp
        server corvus 192.168.1.10:2525 send-proxy-v2
    ```

As with the HTTP/HTTPS ports, publish the stream port on `127.0.0.1` when the tunnel runs on the
same host, or let a firewall allow only the tunnel's address.

## IP bans { #ip-bans }

Streams refuse clients whose address is [banned](../security/bans.md): manual bans, automatic bans
and bad-behaviour bans, the same list the proxy hosts use. An IPv6 ban of a `/64` covers the whole
network, a ban of one IPv6 address only that address, and IPv4 clients that arrive as IPv4-mapped
IPv6 addresses (`::ffff:192.0.2.7`) are matched as IPv4. Behind a tunnel that sends the PROXY
protocol, the address checked is the one in the header (from the trusted sources).

A refused client gets no data and the service never sees the connection:

| Stream | What a banned client sees |
|---|---|
| **TCP** (plain, also TLS passed through to the service) | The connection is accepted and closed at once, before Corvus reads or forwards a byte. Protocols where the server speaks first (SMTP, SSH) are unaffected for everyone else |
| **TCP with a certificate** (Corvus terminates TLS) | The TLS handshake fails with an alert before any certificate is sent |
| **UDP** | Its datagrams are dropped without an answer (each one is checked and counted as a refusal) |

How soon a change applies:

- A manual ban or unban: within about 2 seconds, at most 6 (changes are written at most every 5
  seconds, and every gateway worker looks for a new list each second).
- An automatic ban: with the same check that bans the client on the proxy hosts, plus up to a
  second.
- A **Ban on bad behaviour immediately** ban: on the proxy hosts it applies to the next request; on
  streams within about 16 seconds, once Corvus has recorded it.
- An expired ban: within about 16 seconds.

!!! warning "Open connections are not closed"
    A ban only refuses new connections. A TCP connection that was open before the ban (an SSH or
    database session, for example) keeps working until either side closes it or it is idle for
    1 hour. A UDP client that was already sending keeps its session as long as it sends at least
    once every 60 seconds. To cut off such a client at once, block its address in a firewall, or
    restart Corvus (`docker compose restart`), which closes every connection, also those of other
    clients. A configuration change does not close them either.

To let banned clients through on one stream (a monitoring port, or a service that does its own
blocking), turn **Apply IP bans** off in its form. The list shows **Bans off** for such streams, and
for the others how many connections (UDP: datagrams) were refused since Corvus started. Streams have no request
log: refusals are counted per stream (Prometheus metric `corvus_stream_ban_rejects_total`) and
logged by the gateway at most once a minute per worker. If the gateway cannot use the ban list
(the file under `/data/run/bans` is missing or damaged), streams let every client through; if
Corvus cannot write it (disk full, wrong permissions), streams keep the previous list and new bans
do not reach them. In both cases the metric `corvus_stream_bans_snapshot_ok` drops to 0 and the
alert **Stream IP bans not applied** fires. The refused counts start with corvus-control; when it
restarts while the gateway keeps running, they also include refusals since the gateway started.

!!! warning "Docker's userland proxy"
    When Docker's userland proxy forwards the published ports (for example Docker Desktop, rootless
    Docker, or IPv6 without ip6tables), every client of a stream has the Docker bridge gateway's
    address (`172.17.0.1` or similar). A ban of that address, for example an automatic ban caused
    by one client of a proxy host, then refuses every client of every stream. Exempt the bridge
    gateway under **Exempt networks** or run Corvus with `network_mode: host`; see
    [behind a TCP tunnel](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol).

Security rules, IP lists, countries and rate limits still apply only to proxy hosts.

## Limits

- Ports Corvus uses itself (80, 443, 9443, its internal ports and the [PROXY protocol
  ports](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol) while they are on) can't be used, and a stream can't
  forward to Corvus's own admin console or internal ports.
- Two enabled streams can't share a port and protocol.
- Idle connections are closed after 1 hour (TCP) or 60 seconds (UDP) without traffic.
- Streams have no request log, and security rules, IP lists, countries and rate limits don't apply
  to them; [IP bans](#ip-bans) do. Restrict access further with a firewall if needed.

Streams are [imported from NPM](../getting-started/migrate-npm.md).
