# Test coverage

This is the record behind the project's answer to the OpenSSF Best Practices criterion
*test_statement_coverage80*: the automated, FLOSS test suites run at least 80% of the
statements of the code the project writes. CI measures it on every pull request and on every
push to `main`, fails below 80%, and prints the numbers in the job summary of the
[ci workflow](https://github.com/corvus-gateway/corvus/actions/workflows/ci.yml).

## What is measured

Everything the project writes that ends up in the released image, per language:

| Language | Code | Tool (FLOSS) | Measure | Gate in CI |
|---|---|---|---|---|
| Go | every package of the module: `control/` (control plane, including `control/cmd/corvus-control`) and `tools/` | `go test -cover` (Go toolchain, BSD-3-Clause) | statements | 80% of all statements, job `go` |
| Lua | `gateway/lua/corvus/*.lua` (gateway modules) and `gateway/redis/*.lua` (the access-queue script run by Valkey) | [LuaCov](https://github.com/lunarmodules/luacov) 0.16.0 (MIT) on LuaJIT | executable lines | 80% of all lines, job `lua` |
| TypeScript | `web/src/` (admin console) | <!-- web-coverage: tool, scope and gate are added by the console coverage change --> | | |

Lua has no FLOSS tool that counts statements; LuaCov counts executable lines, and the
gateway code is written one statement per line, so the two are the same thing in practice.

## What is not measured, and why

Nothing the project writes in Go or Lua is excluded: there are no exclusion lists in the Go
command or in `gateway/test/.luacov`, the tools in `tools/` that have no tests yet count with
0%, and a Lua file that no test loads counts as not covered.

Not measured, because it is not code written by the project or not program code:

- **Third-party code**: Go modules (`go.sum`), npm packages, and OpenResty, nginx, LuaJIT,
  OpenSSL, PCRE2 and zlib, which are compiled from upstream sources (`deploy/openresty/build.sh`).
  The repository contains no vendored or generated source files.
- **Tests and test helpers**: `*_test.go`, `gateway/test/`, `web/tests/`.
- **Shell scripts** (`deploy/entrypoint.sh`, `deploy/openresty/build.sh`, `deploy/dev/*.sh`,
  `website/build.sh`): there is no FLOSS statement-coverage tool for POSIX `sh` that the
  project could run in CI. The entrypoint is exercised by the image smoke tests and the
  integration suite on every pull request.
- **Templates and static pages** (`gateway/html/*.html`, nginx configuration templates): not
  statements of a programming language. The configuration the control plane renders from
  them is checked by Go tests and loaded by a real gateway in the integration suite.
- **The documentation site** (`website/`): content and build glue, not part of the product.

The integration suite (`deploy/dev/itest.sh`) and the upgrade test drive the real image and
are not counted in these numbers; the percentages come from unit tests alone.

## Current numbers

Measured on 2026-12-02 on the branch that added this file (commit history has the later
values; CI prints the current ones in the job summary of every run).

| Language | Covered | Notes |
|---|---:|---|
| Go, all packages | **88.2%** of 15,014 statements | control plane alone: 90.4% of 14,584; `tools/corvus-bundle` 92.4%, `tools/corvus-loadtest` 0% (load generator, run by hand against a test stack) |
| Lua, all files | **98.0%** of 2,059 lines | lowest file: `gateway/redis/waitroom.lua` 90.0% |
| TypeScript | <!-- web-coverage: number --> | |

Go packages below 85%:

| Package | Statements | Covered |
|---|---:|---:|
| `tools/corvus-loadtest` | 364 | 0.0% |
| `control/cmd/corvus-control` | 412 | 29.6% |
| `control/internal/seal` | 32 | 78.1% |
| `control/internal/signin` | 249 | 79.1% |
| `control/internal/feeds` | 245 | 81.6% |
| `control/internal/recovery` | 48 | 83.3% |
| `control/internal/backup` | 433 | 83.8% |

The other 26 packages are between 85% and 100%.

`control/cmd/corvus-control` is the program's `main`: start-up wiring (listeners, signal
handling, starting OpenResty and Valkey) that unit tests reach only in part. It is run on
every pull request by the image smoke tests, the integration suite and the upgrade test.

Lua per file:

| File | Lines | Covered |
|---|---:|---:|
| `gateway/lua/corvus/accesslog.lua` | 65 | 100.0% |
| `gateway/lua/corvus/body.lua` | 256 | 95.3% |
| `gateway/lua/corvus/challenge.lua` | 136 | 100.0% |
| `gateway/lua/corvus/crypto.lua` | 52 | 100.0% |
| `gateway/lua/corvus/headers.lua` | 46 | 97.8% |
| `gateway/lua/corvus/ipkey.lua` | 27 | 100.0% |
| `gateway/lua/corvus/iplist.lua` | 101 | 100.0% |
| `gateway/lua/corvus/login.lua` | 150 | 100.0% |
| `gateway/lua/corvus/page.lua` | 33 | 100.0% |
| `gateway/lua/corvus/rules.lua` | 716 | 98.3% |
| `gateway/lua/corvus/ualist.lua` | 14 | 100.0% |
| `gateway/lua/corvus/underattack.lua` | 22 | 100.0% |
| `gateway/lua/corvus/waitroom.lua` | 341 | 97.9% |
| `gateway/redis/waitroom.lua` | 100 | 90.0% |

Before this measurement was added (2026-12-02): Go was gated on the control plane only
(`-coverpkg=./control/...`), and the Lua tests had never been measured; they covered 60.3%
(`rules.lua` 31%, `waitroom.lua` 21%). `gateway/test/rules_request_test.lua` and
`gateway/test/waitroom_access_test.lua` were written to close that gap: they run the
request handlers end to end against stand-ins for the OpenResty API, with the real
challenge, login, IP list and queue-script code underneath.

## Run it locally

Go (the command CI runs; `-race` needs cgo and a C compiler):

```sh
mkdir -p control/internal/webui/dist && touch control/internal/webui/dist/.gitkeep
go test -race -coverpkg=./... -coverprofile=cover.out ./...
go tool cover -func=cover.out | tail -1      # total
go tool cover -html=cover.out                # line by line, in a browser
```

Lua (needs `luajit` and LuaCov: `luarocks install luacov 0.16.0`):

```sh
gateway/test/coverage.sh        # per-file table; fails below 80%
```

The script runs every `gateway/test/*_test.lua` with LuaCov and the JIT compiler off (line
hooks do not fire in compiled traces), then prints LuaCov's summary.

## Related

- Test policy: [CONTRIBUTING.md](../../CONTRIBUTING.md#test-policy)
- Regression tests for fixed bugs: [regression-tests.md](regression-tests.md)
