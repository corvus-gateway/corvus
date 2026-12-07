---
description: "Redirect one domain to another address, such as an old domain to the new one or example.com to www, with Corvus redirection hosts."
---

# Redirection hosts

A redirection host sends visitors of one domain to another address, for example an old domain to
the new one, or `example.com` to `www.example.com`.

![Redirection hosts](../img/redirection-hosts.png){ .shot }

Click **Add redirection** and set:

| Field | Meaning |
|---|---|
| **Domains** | The domains to answer |
| **Scheme** | `auto` keeps the request's scheme (http or https); or always `http` / `https` |
| **Target domain** | Where to send visitors, without `http://`. A port and a path may be added: `example.com`, `example.com/blog` |
| **Status code** | `301` permanent (default), `302` temporary, `303`, `307` / `308` (keep the request method) |
| **Preserve path** | Appends the request path and query to the target: `old.example.com/a?b=1` → `new.example.com/a?b=1`. When off, every request goes to the target address |
| **TLS** | Certificate, Force HTTPS and HTTP/2, as for proxy hosts |
| **Protection → Block known exploit paths** | Blocks common attack patterns: SQL injection, path traversal, scanner probes. On by default for new redirects |
| **Advanced → Advanced nginx config** | Administrators only (read-only for everyone else), checked with the same rules as proxy hosts. If it defines `location / { … }`, that location replaces the redirect |
| **Status → Enabled** | When off, the redirect is kept but not deployed |
| **Notes** | Optional, for people only ([as for proxy hosts](proxy-hosts.md#notes)) |

IP bans and security rules that apply to all hosts always protect redirection hosts, and exploit
blocking applies when **Block known exploit paths** is on.

Redirection hosts are [imported from NPM](../getting-started/migrate-npm.md).

## Redirect `example.com` to `www.example.com` { #redirect-example-com-to-www-example-com }

1. Set **Domains** to `example.com`, **Target domain** to `www.example.com`, **Status code** to
   `301`, and turn on **Preserve path**.
2. In **TLS**, select or request a certificate that covers `example.com`. Without a certificate,
   `https://example.com` cannot redirect. **Force HTTPS** is greyed out in the console until a
   certificate is selected, and the API refuses `ssl_forced` without one
   (`HTTPS redirect requires a certificate`).
3. Make sure `example.com` is not also listed on a proxy host or another redirection host; saving
   fails with `example.com is already used by proxy host #N`.
