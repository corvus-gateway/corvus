# Release signing: what is signed, how to verify it, and Git tags

## What is signed today

| Release result | Signature | How to verify |
|---|---|---|
| Container image `ghcr.io/corvus-gateway/gateway:<version>` (amd64, arm64), and from 1.10.9 the same digest as `docker.io/corvusgateway/gateway:<version>` | Keyless Sigstore signature (cosign) and SLSA v1.0 build provenance, made by `.github/workflows/build-image.yml` | [Verify the image](https://corvusgateway.org/docs/reference/hardened/#verify-the-image) |
| Release files: SBOMs, provenance, image digest | `SHA256SUMS` signed keylessly (`SHA256SUMS.sigstore.json`) | same page, "Check the downloaded files" |
| Source archive `corvus-<version>-source.tar.gz` (first release after 1.10.8) | listed in the signed `SHA256SUMS` | same page |

Keyless signing means there is no long-lived private key: GitHub Actions receives a short-lived
certificate from Sigstore's Fulcio for the workflow identity
`https://github.com/corvus-gateway/corvus/.github/workflows/build-image.yml@refs/tags/v…`, and the
signature is recorded in the public Rekor log. Users need no public key file; they pin that
identity and the issuer `https://token.actions.githubusercontent.com` in the verify command.
Nothing that can sign is stored on GitHub Releases or GHCR, the sites that distribute the software.

Checked on 2 December 2026 against 1.10.8 with cosign 3.0.2 and GitHub CLI 2.106, using the
documented commands unchanged:

- `cosign verify ghcr.io/corvus-gateway/gateway:1.10.8 …` — passed
  (`sha256:9a469e57d0b96a7ad02687f0787112510c346c0bd2fb530876ba4ad248fdff43`); with another
  repository as the identity it fails with "no matching CertificateIdentity".
- `gh attestation verify oci://…:1.10.8 --owner corvus-gateway --signer-workflow …/build-image.yml` — passed.
- `cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json …` — "Verified OK", and
  `sha256sum -c SHA256SUMS` — all five files OK.

## Git tags: current state

Counted on 2 December 2026 (`git cat-file -p <tag>`), 79 tags:

- 64 annotated tags (`v1.0.3-rc.1` … `v1.10.8`): **not signed**.
- 15 lightweight tags (`v1.0.0` … `v1.2.2-rc.1`): a lightweight tag cannot carry a signature.
  14 of them point at commits that GitHub signed when it merged the pull request; that is a
  signature on the commit by GitHub, not a release signature by the project.

So no release tag is cryptographically signed. Existing tags are left as they are: replacing a
published tag would change what `refs/tags/v…` means for people who already fetched it, and the
image signatures name those refs. For these releases the link between a tag and what was shipped
is the signed build provenance, which records the commit; the verification page shows how to
compare it with a checkout.

## Git tags: procedure from the next release

Signing a tag needs a key that only the maintainer holds, so this part starts when the
maintainer has created one. The procedure:

1. Once: create a dedicated signing key that never leaves the maintainer's machine or hardware
   token (SSH `ed25519` with a passphrase, or OpenPGP). Add the public key to the maintainer's
   GitHub account as a *signing key* and, by pull request, to `.github/allowed_signers` in this
   repository (`<email> namespaces="git" ssh-ed25519 AAAA…`). The private key is not uploaded
   anywhere.
2. Once: `git config gpg.format ssh`, `git config user.signingkey <path to the public key>`,
   `git config tag.gpgSign true`.
3. Each release candidate and release: `git tag -s vX.Y.Z -m "Corvus X.Y.Z"` instead of
   `git tag -a`, then push the tag as before. GitHub shows the tag as *Verified*.
4. Anyone verifies with
   `git -c gpg.ssh.allowedSignersFile=.github/allowed_signers tag -v vX.Y.Z`.
5. Replacing the key: add the new public key to `.github/allowed_signers` with a `valid-after`
   date and give the old one a `valid-before` date, in one pull request.

Until step 1 is done, the badge answer for `version_tags_signed` is "Unmet".
