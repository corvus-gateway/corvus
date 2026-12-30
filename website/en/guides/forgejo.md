---
description: "How to put Forgejo or Gitea behind Corvus: the proxy host, ROOT_URL and REVERSE_PROXY_TRUSTED_PROXIES, Git over SSH through a Corvus stream, upload limits, and avoiding false 401 bans."
keywords: [Forgejo, Gitea, reverse proxy, Git over SSH, stream, REVERSE_PROXY_TRUSTED_PROXIES, 413, 401]
---

# Forgejo or Gitea behind Corvus

Forgejo and Gitea use the same configuration keys, so this guide covers both.
The examples use Forgejo; where Gitea differs (such as the `GITEA__` environment
variable prefix instead of `FORGEJO__`), both are shown.

## 1. Add the proxy host { #add-proxy-host }

Create a proxy host for your Forgejo domain. Give Forgejo its own subdomain
(for example `git.example.com`): Forgejo's reverse-proxy documentation warns that
serving it on a subpath can make it insecure, and the container registry always
uses the fixed path `/v2`.

Set **Forward target** to:

| Field | Value |
|---|---|
| **Scheme** | `http` |
| **Host / IP** | the container name, for example `forgejo` (or `gitea`) |
| **Port** | `3000` |

Corvus must share a Docker network with the Forgejo container: add that network
to the `corvus` service, as in
[Connect Corvus to your other containers](../getting-started/first-host.md#before-you-start).
Use the container name as **Host / IP** and port `3000` (the port Forgejo
listens on **inside** its container). See
[Forward targets](../proxy/proxy-hosts.md#forward-targets).

Issue a Let's Encrypt certificate and turn on **Force HTTPS**. See
[Certificates](../proxy/certificates.md) if the host has no certificate yet.

## 2. Configure Forgejo { #configure-forgejo }

Set two keys in Forgejo's `app.ini` so clone URLs, email links, and visitor IP
logging work behind Corvus:

- `[server] ROOT_URL = https://git.example.com/` makes clone URLs and links in
  emails use HTTPS and your public domain.
- `[security] REVERSE_PROXY_TRUSTED_PROXIES` lists the addresses allowed to
  send `X-Forwarded-For` and `X-Real-IP`. The default is `127.0.0.0/8,::1/128`,
  so without this setting Forgejo records the Corvus container's address instead
  of the visitor's. Set it to the Corvus container's address or the shared
  Docker network's subnet (for example `172.18.0.0/16`).

In `app.ini`:

```ini
[server]
ROOT_URL = https://git.example.com/

[security]
REVERSE_PROXY_TRUSTED_PROXIES = 172.18.0.0/16
```

If you configure the Docker container with environment variables instead of
editing `app.ini`, use the `FORGEJO__section__KEY` prefix (or `GITEA__section__KEY`
for Gitea):

```yaml
environment:
  - FORGEJO__server__ROOT_URL=https://git.example.com/
  - FORGEJO__security__REVERSE_PROXY_TRUSTED_PROXIES=172.18.0.0/16
  # For Gitea, use GITEA__server__ROOT_URL and GITEA__security__REVERSE_PROXY_TRUSTED_PROXIES
```

Corvus replaces `X-Forwarded-For` with the single verified visitor IP and sets
`X-Real-IP` to the same address, so Forgejo sees the real visitor. See
[What your service receives](../proxy/proxy-hosts.md#what-your-service-receives).

## 3. Git over SSH { #git-over-ssh }

HTTP proxy hosts do not carry SSH traffic. You have two options:

### Option A: Publish Forgejo's SSH port directly { #publish-ssh-directly }

Publish Forgejo's SSH port directly from its own container in `docker-compose.yml`
(for example `2222:22`). Corvus is not involved in SSH traffic. Set `[server] SSH_PORT = 2222` in
Forgejo so the clone URLs show the published host port.

### Option B: Forward SSH through a Corvus stream { #forward-ssh-through-corvus }

1. In Corvus, open **Streams** and click **Add stream**.
2. Set **Incoming port** to `2222` and **Protocol** to **TCP**.
3. Set **Forward to** to the Forgejo container name and the port Forgejo
   actually listens on for SSH inside its container. Check your image: the
   standard image runs OpenSSH on `22`, whereas the rootless image and the
   built-in SSH server listen elsewhere (commonly `2222`).
4. Publish port `2222` in Corvus's `docker-compose.yml` (`"2222:2222"`), as in
   [Streams](../proxy/streams.md#publish-the-port).
5. In Forgejo's `app.ini`, set `[server] SSH_PORT = 2222` (and `SSH_DOMAIN` if
   different from `ROOT_URL`) so clone URLs in the web UI show the right port.
   Note that `SSH_PORT` only changes the displayed port, while `SSH_LISTEN_PORT`
   (used by Forgejo's built-in SSH server) defaults to `SSH_PORT`. If you use
   the built-in SSH server, also set `SSH_LISTEN_PORT` to the container port
   (for example `2222`), or the listener will move too.

These steps were tested with Corvus 1.13.0 and the standard Forgejo image
(`codeberg.org/forgejo/forgejo:17.0.5`, OpenSSH on `22`): clones and pushes
over HTTPS and over SSH through the stream both worked. With that image,
`SSH_PORT = 2222` does not move OpenSSH, so **Forward to** stays on port `22`.

Streams have no request log and security rules do not apply to them, but
[IP bans do](../proxy/streams.md#ip-bans): a banned address cannot open new SSH
connections. Forgejo sees SSH connections as coming from the Corvus container,
not from the visitor, unless you set up the next section.

### Optional: the visitor's address over SSH { #ssh-proxy-protocol }

Forgejo's built-in SSH server can read the visitor's address from a PROXY
protocol header sent by Corvus. OpenSSH in the standard image cannot, so this
works only with the built-in server.

1. In Forgejo, turn on the built-in server and the PROXY protocol:

    ```ini
    [server]
    START_SSH_SERVER = true
    SSH_LISTEN_PORT = 2222
    SSH_SERVER_USE_PROXY_PROTOCOL = true
    ```

    As environment variables: `FORGEJO__server__START_SSH_SERVER=true`,
    `FORGEJO__server__SSH_LISTEN_PORT=2222` and
    `FORGEJO__server__SSH_SERVER_USE_PROXY_PROTOCOL=true` (`GITEA__` for Gitea).

2. In the stream, set **Forward to** to port `2222` and turn on **Send PROXY
   protocol to the backend**. See [PROXY protocol](../proxy/streams.md#proxy-protocol).

Change both sides together. Once Forgejo expects the header, SSH connections
without it fail, and `git` only says "Please make sure you have the correct
access rights and the repository exists". This was tested with the same image
and the built-in server on `2222`: with both settings on, Forgejo received the
visitor's address in the header and clones worked.

## 4. Raise the upload size limit for big pushes { #upload-size }

Corvus's default **Maximum upload size** is `100 MB`. Large pushes over HTTPS,
Git LFS objects, and container image layers can exceed 100 MB and fail with
`413`.

In the proxy host settings, raise **Maximum upload size** (Forgejo's nginx
examples use `512M`) or set it to `0` for no limit. See
[Maximum upload size](../proxy/proxy-hosts.md#advanced).

## 5. Avoid false 401 bans { #avoid-false-401-bans }

Git over HTTPS answers `401` to the first request for a private repository, and
the client then retries with credentials. CI runners that clone often can
collect many `401` responses from one address. Two optional ban settings in
Corvus can ban them, and they need different fixes:

- **Ban on bad behaviour immediately**: By default, 10 error responses in 60 seconds
  per IP and site trigger a ban, and **Status codes** includes `401`. Any one of
  these changes can prevent false bans: add trusted runner addresses to **Exempt
  networks**, raise **Error responses**, remove `401` from **Status codes**, or
  add the Forgejo host to **Hosts and paths left out of bad behaviour**.
  Exempting the runner addresses keeps protection for everyone else. Excluding
  the whole host stops all bad-behaviour counting there, including `401` responses
  from password guessing and `404` responses from path probes.
- **Also ban suspected scanners**: **Exempt networks** works here too, or add
  the Forgejo host to **Hosts and paths left out of scanner detection**.

See [Automatic bans](../security/bans.md) for how both settings work.

## 6. What not to put in front of the whole host { #whole-host-settings }

`git`, Forgejo Actions runners, and `docker login` / `docker push` cannot solve
a browser challenge or get past the Corvus login page. Do not turn on **Under
attack mode**, an **Access queue**, or a **Login page** for the whole host.
Limit those to browser paths with security rules, or rely on Forgejo's own
sign-in. See [Challenge & under attack](../security/challenge.md).

## 7. Check that it worked { #verify }

1. Clone a repository over HTTPS and over SSH.
2. For web requests, check both Forgejo's admin panel and Corvus's **Traffic
   monitor**: both should show your real public IP, not Corvus's container
   address.
