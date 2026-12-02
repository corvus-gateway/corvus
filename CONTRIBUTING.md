# Contributing to Corvus

Thanks for your interest! Every kind of help is welcome — bug reports, false-positive reports,
ideas, translations, documentation fixes and code. You don't need to get everything right the
first time; small and imperfect contributions are fine, and we're happy to help finish them.

Please be kind to each other — see the [Code of Conduct](CODE_OF_CONDUCT.md).

New here? The **[contributor guide](https://corvusgateway.org/docs/contributing/)** explains how
the gateway, control plane and console fit together, how to run the checks locally as CI does,
and how to translate the console. Where to ask, report and follow the project is on the
[community page](https://corvusgateway.org/docs/community/); small starter tasks are labelled
[good first issue](https://github.com/corvus-gateway/corvus/labels/good%20first%20issue).

## Asking and reporting

- **Questions, ideas, showing your setup:** [Discussions](https://github.com/corvus-gateway/corvus/discussions).
- **Bugs and feature requests:** [open an issue](https://github.com/corvus-gateway/corvus/issues/new/choose).
  A short description is enough; the version (bottom of the console sidebar, or your image tag)
  helps.
- **A legitimate request was blocked (false positive):** use the *Blocked by mistake* issue form.
  The rule or signature name from *Rule events* / *Events* and a redacted example help most.
- **Security vulnerabilities:** please do **not** open an issue — see [SECURITY.md](SECURITY.md).

## Pull requests

1. Fork the repository and create a branch.
2. Make your change. Keep it to one topic if you can — it makes review faster.
3. Open a pull request (a draft is fine if you want early feedback).

CI checks run automatically (Go vet and tests, TypeScript build, Lua syntax, dependency audits).
If something fails and you're not sure why, just ask in the pull request.

A few things we look for before merging — we can help with any of them:

- **Tests:** new functionality gets automated tests (Go unit tests, fuzz tests for parsers, or a
  case in `deploy/dev/itest.sh`), and bug fixes ideally get a test that fails without the fix.
  Changes to the rules engine, authentication or configuration generation are not merged without
  tests. If you don't know how to test something, open the PR anyway and we'll work it out together.
- **Style:** Go code follows [Effective Go](https://go.dev/doc/effective_go) and is formatted with
  `gofmt`; `gofmt` and `go vet` run in CI and must pass. TypeScript is compiled in strict mode
  (`npm run build` fails on type errors); follow the style of the surrounding code. Lua files must
  compile with LuaJIT (checked in CI).
- **Text in the console:** define new keys in the Korean source dictionaries in `web/src/locales/`
  (`ko.ts` or a `*.i18n.ts` module; an English text there is fine) and add the English text to`
  `en.ts` / `en/*.ts` (the type check requires it). Other languages are welcome but optional; they fall
  back to English. See [Translating](https://corvusgateway.org/docs/contributing/#translating).
- **License:** by contributing you agree that your contribution is licensed under the
  [Apache License 2.0](LICENSE).

All changes, including the maintainer's own, reach `main` through a pull request with passing checks.

### Test policy

New functionality **must** come with automated tests, and bug fixes should add a test that fails
without the fix. A pull request that adds behaviour without tests is not merged until tests are
added (we are happy to help write them).

CI measures how much of the project's own code the tests run and fails below 80%:

- **Go** (control plane and `tools/`, every package): statement coverage with `go test -cover`.
- **Lua** (gateway modules and the Redis script): line coverage with LuaCov,
  `gateway/test/coverage.sh`.
<!-- web-coverage: the console (TypeScript) gate is added here by the console coverage change -->

What is measured, with which tools, the current numbers and how to run the same measurement
locally are in [docs/assurance/test-coverage.md](docs/assurance/test-coverage.md). The bug fixes
of the last six months and their regression tests are listed in
[docs/assurance/regression-tests.md](docs/assurance/regression-tests.md).

### What reviewers check

- The change does what the description says, and nothing unrelated.
- Tests cover the new behaviour; CI is green.
- Input from users or the network is validated; no secrets in logs or API responses.
- Configuration rendered for nginx stays valid (`openresty -t`) and existing configurations keep
  working after an upgrade.
- User-facing changes update the documentation (`website/`) and console strings.

See also [GOVERNANCE.md](GOVERNANCE.md), [ROADMAP.md](ROADMAP.md),
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and
[docs/SECURITY-ASSURANCE.md](docs/SECURITY-ASSURANCE.md).

## Development setup

Requirements: Go (version from `go.mod`), Node.js 22+, Docker.

```bash
npm --prefix web ci && npm --prefix web run build      # admin UI → embedded into the Go binary
go test ./control/...                                   # unit tests
for f in gateway/test/*_test.lua; do luajit "$f"; done # Lua unit tests (pure helpers)
go build -o bin/corvus-control ./control/cmd/corvus-control
CORVUS_GATEWAY=0 CORVUS_ADMIN_TLS=0 CORVUS_DATA_DIR=./tmp bin/corvus-control   # console only
```

Full image: `docker build -f deploy/Dockerfile -t corvus .` (compiles OpenResty, takes a while).
`deploy/dev/` contains a test stack (Pebble ACME CA, demo backend) and the integration suite
`deploy/dev/itest.sh`. CI runs it on every pull request against the image built from it, then an
upgrade test from the latest release; both run locally the same way:

```sh
docker build -f deploy/Dockerfile -t corvus/gateway:ci .
CORVUS_IMAGE=corvus/gateway:ci deploy/dev/ci-itest.sh
deploy/dev/upgrade-test.sh ghcr.io/corvus-gateway/gateway:latest corvus/gateway:ci
```

The HTTP API used by the console is described in [docs/API.md](docs/API.md).
