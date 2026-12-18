# Continuity: taking over if the maintainer is unavailable

This is the procedure behind [GOVERNANCE.md, *Continuity*](../../GOVERNANCE.md#continuity). It is
written for the continuity owner, [@thering79](https://github.com/thering79), who does not work on
Corvus day to day.

## When to take over

Take over when the maintainer, [@moonjikwang](https://github.com/moonjikwang), has not answered
issues, pull requests or direct messages for 7 days, or a private security report has had no
acknowledgement for 5 days ([SECURITY.md](../../SECURITY.md) promises one within 7), or the
maintainer is known to be unable to work on the project. Until then, do nothing: the project does
not need two people merging at once.

## What the project depends on

| Asset | Where | Who holds it | What the continuity owner may need to do |
|---|---|---|---|
| Source, issues, pull requests, Discussions, security advisories | GitHub organization `corvus-gateway` | Organization owners: @moonjikwang and @thering79 | Nothing to hand over: an owner has full access |
| Container images on GHCR (`ghcr.io/corvus-gateway/gateway`) | Same organization | Published by the release workflow with `GITHUB_TOKEN` | Nothing: releases publish them |
| Image and release signatures | Keyless Sigstore signing in GitHub Actions | The workflow, not a person | Nothing: there is no private key ([release-signing.md](release-signing.md)) |
| Docker Hub mirror (`docker.io/corvusgateway/gateway`) | Docker Hub account `corvusgateway`; repository secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` | @moonjikwang and @thering79 | If a release fails at the Docker Hub login, sign in, create a new access token and replace `DOCKERHUB_TOKEN` (repository *Settings → Secrets and variables → Actions*). Deleting the two secrets makes releases skip Docker Hub and publish to GHCR only |
| Website (`corvusgateway.org`) | Built and deployed to GitHub Pages by `.github/workflows/docs.yml`; the domain and its DNS are at the registrar | @moonjikwang and @thering79 | Keep the domain renewed and its DNS pointing to GitHub Pages |
| Managed rule bundle signing key (Ed25519) | Offline; the public key is in the binary | @moonjikwang and @thering79 | Only needed to publish new rule bundles. If the key is lost, ship a new public key in a release ([network-and-crypto.md](network-and-crypto.md)) |
| OpenSSF Best Practices entry (project 16315) | bestpractices.dev | @moonjikwang | Ask bestpractices.dev to add the new maintainer if the maintainer cannot |

## Steps

1. Open a Discussion in *Announcements*, pin it, and say who is acting for the project and why.
2. Decide who maintains the project: yourself, or a contributor with a record of good pull
   requests (see the merged pull requests and the release notes). On
   [github.com/orgs/corvus-gateway/people](https://github.com/orgs/corvus-gateway/people), invite
   them and give them access to the `corvus` repository: **write** to merge pull requests and push
   release tags, **admin** to also see private security reports and change secrets and settings.
   Add them to the roles table in GOVERNANCE.md through a pull request.
3. Security reports arrive as private advisories under the repository's *Security* tab. Make sure
   someone answers them within the times SECURITY.md promises.
4. Merging needs no local setup: a pull request can be merged on GitHub once the required checks
   (go, web, lua, integration) pass; no approving review is required.
5. To publish a release, following the policy in [GOVERNANCE.md, *Releases*](../../GOVERNANCE.md#releases).
   The usual way is to push the tag with Git. Without a local Git setup, use the web interface:
    1. On the repository's *Releases* page choose *Draft a new release*, type the new tag
       `vX.Y.Z-rc.1` with target `main`, mark it as a pre-release and publish it. Publishing creates
       the tag, which starts `release.yml`; it runs `build-image.yml`, which builds, tests, signs
       and publishes the image and attaches the SBOMs and provenance to that release. (Saving it
       only as a draft does not create the tag.)
    2. Test the candidate image, then create the final tag `vX.Y.Z` on the same commit the same
       way, without the pre-release mark.
    3. Write the release notes (user-visible changes, upgrade steps, security advisories) in each
       release. If the tag was pushed with Git instead, the workflow creates the release as a
       draft, and it must be published by hand after the notes are written.
6. Rotate what the previous maintainer held: create a new Docker Hub access token and replace
   `DOCKERHUB_TOKEN`, and review the organization's members and access.

## Keeping this working

- Organization owners keep two-factor authentication turned on.
- Once a year the continuity owner checks that they can still sign in to GitHub, Docker Hub and
  the domain registrar and open the rule-bundle key, and that this page still matches the project.
