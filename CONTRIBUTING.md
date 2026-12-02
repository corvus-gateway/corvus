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
- **Style:** contributions follow the style guide of their language, and CI enforces it
  (see [Coding style](#coding-style) for the guides and the commands).
- **Text in the console:** define new keys in the Korean source dictionaries in `web/src/locales/`
  (`ko.ts` or a `*.i18n.ts` module; an English text there is fine) and add the English text to`
  `en.ts` / `en/*.ts` (the type check requires it). Other languages are welcome but optional; they fall
  back to English. See [Translating](https://corvusgateway.org/docs/contributing/#translating).
- **License:** by contributing you agree that your contribution is licensed under the
  [Apache License 2.0](LICENSE).

All changes, including the maintainer's own, reach `main` through a pull request with passing checks.

### Test policy

New functionality **must** come with automated tests, and bug fixes should add a test that fails
without the fix. CI measures statement coverage of the Go control plane and fails below 80%. A pull request that adds behaviour without tests is not merged until tests are
added (we are happy to help write them).

### Coding style

Contributions must follow these style guides. Each is checked automatically on every pull request,
and a pull request is not merged while a check fails.

| Language | Style guide | Enforced by (CI job) | Run locally |
|---|---|---|---|
| Go (control plane, tools) | [Effective Go](https://go.dev/doc/effective_go) and the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments); formatting is `gofmt`'s | `gofmt -l`, `go vet` (`go`) | `gofmt -l control tools` (must print nothing), `go vet ./...` |
| TypeScript / React (console) | The [typescript-eslint](https://typescript-eslint.io/users/configs) `recommended` and `stylistic` rule sets on top of ESLint `recommended`, the [Rules of Hooks](https://react.dev/reference/rules), and the [ESLint Stylistic](https://eslint.style/rules) formatting rules listed in [`web/eslint.config.js`](web/eslint.config.js) (double quotes, semicolons, two-space indentation, trailing commas); strict TypeScript | ESLint with no warnings allowed, `tsc` (`web`) | `npm --prefix web run lint`; `npm --prefix web run format` fixes formatting; `npm --prefix web run build` |
| Lua (gateway) | The [LuaRocks style guide](https://github.com/luarocks/lua-style-guide), with two-space indentation and the settings in [`stylua.toml`](stylua.toml); no unused or undeclared names ([`.luacheckrc`](.luacheckrc)) | [luacheck](https://github.com/lunarmodules/luacheck) 1.2.0, [StyLua](https://github.com/JohnnyMorganz/StyLua) 2.6.0 `--check`, LuaJIT syntax check (`lua`) | `luacheck gateway`; `stylua --check gateway` (`stylua gateway` reformats) |

An exception to a rule must be rare and carry its reason on the same line
(`// eslint-disable-next-line <rule> -- reason`, `-- luacheck: ignore <code> -- reason`,
`-- stylua: ignore`), so that it can be reviewed.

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
