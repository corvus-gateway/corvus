# Statement coverage of the admin console (web/src)

This page records how statement coverage of the TypeScript / React code of the admin console
is measured, what the number is, and what it does not include. It covers the `web/` part of
the project only; the Go and Lua parts are measured separately.

The "Before" row was measured on 2026-12-03 on the branch that added the suite. The current
figures are from the latest successful run of the ci workflow on `main` when this page was
updated: [run 48763260750](https://github.com/corvus-gateway/corvus/actions/runs/48763260750),
commit `fda4f58`, 2026-12-11 (log of the `console-e2e` job and its `coverage-summary.json`
artifact).

## Result

| | Statements | Branches | Functions | Lines |
|---|---:|---:|---:|---:|
| Before (every screen opened once, nothing filled in) | 36.67 % (1727 / 4710) | – | – | – |
| Now (end-to-end suite, 82 tests) | **80.88 % (4273 / 5283)** | 67.33 % | 77.43 % | 83.71 % |

The statement total grew from 4710 to 5283 because source files the browser never loads are
now added to the report with every statement uncovered (see "What is counted"), and because
the console has grown since (the accessibility fixes first, then helpers moved into `src/lib`
and new features).

| Directory | Files | Statements | Covered | % |
|---|---:|---:|---:|---:|
| `src` (entry, router) | 4 | 157 | 144 | 91.72 |
| `src/components` | 21 | 847 | 685 | 80.87 |
| `src/components/layout` | 3 | 126 | 120 | 95.24 |
| `src/components/ui` | 7 | 338 | 300 | 88.76 |
| `src/hooks` | 2 | 52 | 50 | 96.15 |
| `src/lib` | 42 | 666 | 496 | 74.47 |
| `src/locales` | 240 | 256 | 256 | 100.00 |
| `src/pages` | 24 | 2841 | 2222 | 78.21 |
| **all of `web/src`** | 343 | 5283 | 4273 | **80.88** |

`src/pages` is below 80 % on its own. What is left there is mostly error branches of forms,
rarely used dialogs, and the parts of the traffic pages that need a running gateway.
`src/lib` is below 80 % in this report too. It holds most of the helpers that the unit tests in
`web/tests` exercise, and those tests are not merged into this number (see "What is counted").

## How it is measured

- Tool: Istanbul. The console is built with `vite-plugin-istanbul`
  (`web/e2e/vite.coverage.config.ts`), which puts statement counters into every file under
  `web/src`. The production build does not use this configuration.
- The instrumented console is embedded into `corvus-control`, which is started with an empty
  data directory and without a gateway. Playwright (Chromium) then drives the real console
  against the real control API: first-run setup, sign-in, creating / editing / deleting every
  kind of object, validation errors, MFA, a read-only account, the keyboard paths. Only the
  statistics endpoints, which need a running gateway, are answered by the test
  (`page.route`).
- The counters are read from the page after each test and before every full page load
  (`web/e2e/tests/fixtures.ts`), merged, and reported by `web/e2e/coverage-report.mjs`.

## What is counted

- Every `.ts` / `.tsx` file under `web/src`: 343 files. **No file or directory is excluded**,
  and there are no `istanbul ignore` comments in the source.
- A source file that no test ever loaded is instrumented by the report script and added with
  all statements uncovered, so it lowers the number instead of disappearing from it.
- The 240 locale files hold 256 statements (one export each) and are all loaded because the
  suite switches the console language. Without them the figure is
  4017 / 5027 = 79.91 %, just under 80 %.
- The unit tests in `web/tests` (`npm test`, Node's test runner, 314 tests in the same run)
  are **not** merged into this number. They run against the same `src/lib` modules, so the real figure for
  `src/lib` is higher than shown; it is not claimed here.

## Limits

- The margin over 80 % is small (0.9 points). The CI gate is set at 80, so a change that adds
  untested console code can fail it; that is the intent.
- Branch coverage is 67.33 %. It is reported, not gated.
- One browser engine (Chromium). Coverage of the code does not depend on the engine, but
  behaviour in Firefox and WebKit is not exercised.
- Code that only runs with a live gateway behind it (live statistics streams) is covered
  through mocked responses, not through a real gateway.

## Run it

```sh
cd web && npm ci && cd e2e && npm ci && npx playwright install chromium
COVERAGE_MIN=80 ./run.sh
```

Needs Node 22 and Go (to build `corvus-control`). The run prints the table above, writes a
line-by-line HTML report to `web/e2e/coverage/index.html` and
`web/e2e/coverage/coverage-summary.json`, and exits non-zero when a test fails or coverage is
below `COVERAGE_MIN`. Details: `web/e2e/README.md`.

## Continuous integration

The job `console-e2e` in `.github/workflows/ci.yml` runs the same script on every pull request
and push with `COVERAGE_MIN=80`, and uploads the HTML report and the Playwright results as
artifacts. Locally the suite takes about 10 minutes on a shared 3-core arm64 machine, plus
about 2 minutes for the two builds.
