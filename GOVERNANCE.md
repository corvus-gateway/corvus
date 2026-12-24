# Governance

Corvus is a small project with one active maintainer and a continuity owner who takes over if the
maintainer is unavailable. This document describes how decisions are made, who does what, and how
the project keeps going without the maintainer.

## Roles

| Role | Who | Responsibilities |
|---|---|---|
| **Maintainer** | [@moonjikwang](https://github.com/moonjikwang) (Jikwang Moon) | Sets direction and the [roadmap](ROADMAP.md); reviews and merges pull requests; cuts releases; handles security reports ([SECURITY.md](SECURITY.md)); enforces the [Code of Conduct](CODE_OF_CONDUCT.md); links new achievements (badges) from the README within 48 hours ([procedure](docs/assurance/achievements.md)); co-owns the GitHub organization with the continuity owner |
| **Continuity owner** | [@thering79](https://github.com/thering79) | Second owner of the `corvus-gateway` GitHub organization; also holds access to the Docker Hub account, the domain registrar account and the rule-bundle signing key. Does not merge, release or moderate in normal times. Takes over, or hands the project to a new maintainer, when the maintainer is unavailable, as described in [Continuity](#continuity) |
| **Contributor** | Anyone who opens an issue, a discussion or a pull request | Follows [CONTRIBUTING.md](CONTRIBUTING.md) and the Code of Conduct |

A contributor who has made several good contributions over time may be invited to become a
maintainer with write access. New maintainers are added by the existing maintainers and listed
here.

## Decisions

- Everyday changes are decided in issues and pull requests. Every change, including the
  maintainer's own, reaches `main` through a pull request with passing CI.
- Larger changes (new features, changes to the configuration format, the API or the security
  model) start as an issue or a discussion so that users can comment before code is written.
- The maintainer makes the final decision. The project prefers few, well-supported features over
  many: see the scope in the [roadmap](ROADMAP.md).
- Design decisions that affect the architecture are recorded in pull request descriptions and in
  [ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Releases

Releases follow semantic versioning. Each version is first published as a release candidate
(`-rc.N`, a pre-release that does not move `:latest`), tested, and then published as the final
version from the same commit. Release notes list user-visible changes and upgrade steps.

Images, release files and the source archive are signed by the release workflow; what is signed,
how to verify it and the state of Git tag signatures are described in
[docs/assurance/release-signing.md](docs/assurance/release-signing.md). Security fixes are listed
in the release notes with their advisories, and the people who reported them are credited there
and in the advisory unless they ask not to be named.

## Continuity

If the maintainer is unavailable, the project must still be able to triage issues, merge changes
and publish releases, including security fixes:

- The `corvus-gateway` GitHub organization has two owners, the maintainer and the continuity
  owner. Either one can grant write or admin access to a new maintainer.
- If the maintainer has not answered issues, pull requests or direct messages for 7 days, or a
  private security report has had no acknowledgement for 5 days, the continuity owner takes
  over. Within a week of taking over they publish any pending security fix, either themselves or
  through a new maintainer they appoint, and announce the change in a pinned Discussion.
- The source, the issue tracker, the container images (GHCR) and the release workflow all live in
  the organization. Releases are built and signed by GitHub Actions with keyless Sigstore signing,
  so publishing a release to GitHub and GHCR needs no personal key or machine.
- The other credentials are the Docker Hub account and its access token (used only for the
  `docker.io` mirror), the registrar account for `corvusgateway.org`, and the offline key that
  signs managed rule bundles. The maintainer and the continuity owner both hold them. Gateways keep
  working without new rule bundles, and a replacement bundle key can be shipped in a new release.
- The project is licensed under Apache-2.0, so anyone can fork and continue it.

The step-by-step procedure is in [docs/assurance/continuity.md](docs/assurance/continuity.md).

The continuity owner does not review or merge in normal times, so the project is still looking for
a second active maintainer to share reviews and releases (see [Roles](#roles) for how maintainers
are added).

## Changes to this document

Changes to governance are made through a pull request and announced in
[Discussions](https://github.com/corvus-gateway/corvus/discussions).
