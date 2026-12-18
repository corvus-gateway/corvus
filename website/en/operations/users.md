---
description: "Corvus users and sign-in: roles, two-step verification, single sign-on (OIDC), API tokens, console protection and the audit log."
---

# Users & sign-in

## Roles

Add teammates under **Users**.

| Role | Can |
|---|---|
| **Administrator** | Everything, including users, SSO and system settings |
| **Operator** | Change proxy hosts, access queues, certificates and rules, and deploy |
| **Viewer** | Read only |

Click the **Name**, **Role** or **Last sign-in** header to sort the user list: once ascending, again
descending, a third time back to the original order. The other lists in the console (certificates,
IP lists, rate limits, API tokens, sign-in users) sort the same way.

## Two-step verification

Every user can turn on two-step verification (TOTP) under **Account security**, with an
authenticator app such as Google Authenticator or 1Password. Save the recovery codes shown once
after setup. Administrators can **Reset MFA** for a user who lost their phone. If the only administrator is
locked out, see [I forgot the password or lost two-step verification](../reference/troubleshooting.md#i-forgot-the-password-or-lost-two-step-verification).

![Account security](../img/account.png){ .shot }

## Single sign-on (OIDC)

Under **SSO** administrators can let users sign in with an OpenID Connect provider: Okta,
Microsoft Entra ID, Google, Keycloak and others. You can limit sign-in to e-mail domains, map
provider groups to roles, and choose whether unknown users are created automatically.

Register the **Redirect URI** the SSO page shows at your provider. It is `https://` when the
console serves TLS, or when it runs with `CORVUS_ADMIN_TLS=false` behind a proxy listed in
`CORVUS_ADMIN_TRUSTED_PROXIES` (or a Corvus proxy host) that sends `X-Forwarded-Proto: https`.

The **Client secret** can also come from a file: mount it as a Docker secret and enter
`file:/run/secrets/oidc_client_secret`. Corvus reads the file at every sign-in, so replacing it
rotates the secret without a restart ([Secrets from a file](../proxy/certificates.md#secrets-from-a-file)).

```yaml
services:
  corvus:
    secrets:
      - oidc_client_secret
secrets:
  oidc_client_secret:
    file: ./secrets/oidc_client_secret
```

A user is bound to the provider account they sign in with (issuer and subject), not only to the
e-mail address:

- A user created automatically on the first SSO sign-in is linked to that provider account.
  **Create users automatically** only creates a user when the e-mail address is verified, the
  same rule as for linking below. To also create users from addresses the provider does not mark
  as verified (a token without an `email_verified` claim), turn on **Create users from unverified
  emails**; with a provider that lets account owners choose their address, this lets anyone get
  around the allowed domains. A token with `email_verified: false` never creates a user, even
  with this option on.
- An existing user (for example one created with a password) is linked on their first SSO sign-in
  only if the provider marks the e-mail address as verified (`email_verified: true`, from the ID
  token or the userinfo endpoint). Otherwise the sign-in is refused; ask the provider to send
  verified e-mails, or remove the user and let SSO create it again.
- Some providers never send `email_verified`, among them **Microsoft Entra ID**. If your provider
  only issues addresses it has verified (for Entra ID: users of your own tenant), turn on
  **The identity provider verifies email addresses**: a sign-in without the claim then links the
  existing user. `email_verified: false` is still refused.
- Once linked, the user signs in through that provider account even if the e-mail changes at the
  provider. Another provider account with the same e-mail is refused.
- Administrators can remove a link with **Unlink SSO** in the user's menu, for example when a
  provider account was replaced. The next verified sign-in links the user again.

Users who already signed in with SSO before an upgrade stay linked to the account they used.
SSO settings saved before **Create users from unverified emails** existed have it turned on when
automatic user creation is on, so new users are still created as before; turn it off unless your
provider needs it (see [Upgrade](../getting-started/upgrade.md#sign-in-and-sso-hardening)).
The e-mail domain limit relies on the e-mail the provider sends: with a provider that does not
verify e-mail addresses (or a multi-tenant application), also restrict who can sign in at the provider.

## API tokens

Scripts and Prometheus use **API tokens** (created on the *API tokens* page) with an
`Authorization: Bearer cvs_…` header. A token has a role and an optional expiry, can't exceed its
creator's role, and is shown only once. When a password changes (an administrator resets it, or
users change their own on the *Account security* page), the user's other sessions end and the API tokens
they created are deleted. See the [HTTP API](../reference/api.md). The token list sorts by name,
last use or expiry; tokens never used or without an expiry stay last.

## Protect the console

- Failed sign-ins are limited per address and per account. After 10 failures to an account in 15
  minutes, the account is locked for a while. A browser that signed in to the account before keeps
  its own count, so failures from elsewhere don't lock you out. Wrong current passwords when
  changing the password or turning off two-step verification count the same way.
- Allow port 9443 only from trusted networks: with **Admin console allowed networks** on the
  *Network* page, by publishing it on a private address only, or with a firewall. ufw and firewalld do
  not filter ports published by Docker ([details](../getting-started/install.md)).
- Locked out by that list? Start the container once with `CORVUS_ADMIN_ALLOW_ANY=1`, fix the list,
  and remove the variable again.
- To reach the console under a name or another IP, add them to its certificate with
  `CORVUS_ADMIN_HOSTS` (see [Configuration](../reference/configuration.md)).
- Opening the console through a proxy host (e.g. `https://corvus.example.com`)? See
  [Open the console at its own domain](#open-the-console-at-its-own-domain).

### Open the console at its own domain { #open-the-console-at-its-own-domain }

1. Point a DNS record such as `corvus.example.com` at the server.
2. Add a proxy host for it: scheme `https`, Host / IP `corvus` (the compose service name), port
   `9443`. Certificate verification can stay on, because the gateway trusts the console's own
   certificate.
3. In the TLS section, request a Let's Encrypt certificate and turn on **Force HTTPS**.
4. Limit who can reach it before making the domain public: **Admin console allowed networks** on the
   *Network* page still works through the proxy host, because the console sees each visitor's own
   address for login limits, allowed networks, sessions, and the audit log. You can also use a
   security rule or IP list on this host. (Behind another reverse proxy, list its address in
   `CORVUS_ADMIN_TRUSTED_PROXIES`.)
5. Optionally stop publishing `9443` to the outside (for example `'127.0.0.1:9443:9443'`) and keep
   an SSH tunnel as a fallback.

!!! warning
    Use `corvus`, not `127.0.0.1`. Inside the container, `127.0.0.1` is mapped to the Docker host,
    so that target only works while port `9443` is published on the host's addresses. (With host
    networking, `127.0.0.1` is correct.)

The proxy hosts list marks this host **Console**, and disabling or deleting it asks for confirmation
(see [Status](../proxy/proxy-hosts.md#status)).

## Audit log

**Audit log** records every administrative action: who changed what, from which IP, and when.
Entries are kept for 365 days (at most the newest 500,000); older ones are removed automatically.
