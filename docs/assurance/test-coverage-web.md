# Statement coverage of the admin console (web/src)

This page records how statement coverage of the TypeScript / React code of the admin console
is measured, what the number is, and what it does not include. It covers the `web/` part of
the project only; the Go and Lua parts are measured separately.

Measured 2026-12-03 on the branch that added the suite.

## Result

| | Statements | Branches | Functions | Lines |
|---|---:|---:|---:|---:|
| Before (every screen opened once, nothing filled in) | 36.67 % (1727 / 4710) | – | – | – |
| Now (end-to-end suite, 73 tests) | **81.71 % (4103 / 5021)** | 67.37 % | 77.56 % | 84.42 % |

The statement total grew from 4710 to 5021 because source files the browser never loads are
now added to the report with every statement uncovered (see "What is counted"), and because
the accessibility fixes added code.

| Directory | Files | Statements | Covered | % |
|---|---:|---:|---:|---:|
| `src` (entry, router) | 4 | 157 | 144 | 91.72 |
| `src/components` | 18 | 826 | 666 | 80.63 |
| `src/components/layout` | 3 | 123 | 117 | 95.12 |
| `src/components/ui` | 7 | 323 | 290 | 89.78 |
| `src/hooks` | 2 | 52 | 50 | 96.15 |
| `src/lib` | 20 | 493 | 397 | 80.53 |
| `src/locales` | 232 | 248 | 248 | 100.00 |
| `src/pages` | 24 | 2799 | 2191 | 78.28 |
| **all of `web/src`** | 310 | 5021 | 4103 | **81.72** |

(The total row is rounded from the same 4103 / 5021; the report prints 81.71 in its summary
line and 81.72 in the table.)

`src/pages` is below 80 % on its own. What is left there is mostly error branches of forms,
rarely used dialogs, and the parts of the traffic pages that need a running gateway.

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

- Every `.ts` / `.tsx` file under `web/src`: 310 files. **No file or directory is excluded**,
  and there are no `istanbul ignore` comments in the source.
- A source file that no test ever loaded is instrumented by the report script and added with
  all statements uncovered, so it lowers the number instead of disappearing from it.
- The 232 locale files hold 248 statements (one export each) and are all loaded because the
  suite switches the console language. Without them the figure is
  3855 / 4773 = 80.77 %.
- The unit tests in `web/tests` (`npm test`, Node's test runner, 143 tests) are **not** merged
  into this number. They run against the same `src/lib` modules, so the real figure for
  `src/lib` is higher than shown; it is not claimed here.

## Limits

- The margin over 80 % is small (1.7 points). The CI gate is set at 80, so a change that adds
  untested console code can fail it; that is the intent.
- Branch coverage is 67.37 %. It is reported, not gated.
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
