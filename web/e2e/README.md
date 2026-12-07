# Console end-to-end, accessibility and coverage checks

Playwright drives the real admin console served by a real `corvus-control` (console only:
`CORVUS_GATEWAY=0`, a throw-away data folder). The same run

- goes through first-time setup and every screen, form, dialog and menu,
- checks each of them with [axe-core](https://github.com/dequelabs/axe-core) (WCAG 2.0 and 2.1,
  level A and AA rules) in the light and the dark theme,
- checks what axe-core cannot: keyboard-only operation, focus order, focus moving into and
  back out of dialogs, visible focus indicators, labels and error messages tied to fields,
  text alternatives of charts, live regions, reflow at 320 px, text spacing,
- checks the pages the gateway shows to visitors (`gateway/html`) the same way,
- measures statement coverage of `web/src` with Istanbul counters built into the console.

What is checked, what was found and fixed, and what still needs a person with a screen reader
is written down in `docs/assurance/accessibility.md`; the coverage numbers and how they are
measured are in `docs/assurance/test-coverage-web.md`.

## Run

```sh
cd web/e2e
npm ci
npx playwright install --with-deps chromium   # once
./run.sh                                      # everything
./run.sh 20-proxy-hosts                       # one spec file
COVERAGE_MIN=80 ./run.sh                      # fail below 80% statements
```

`run.sh` builds the console with coverage counters into `control/internal/webui/dist`, builds
`corvus-control` with it, runs the specs and prints the coverage table. Afterwards run
`npm --prefix web run build` again before building a binary for real use.

The `overrides` block in `package.json` pins test-exclude's `glob` and `minimatch` to the fixed majors; drop it once test-exclude itself depends on fixed versions.

Results:

- `coverage/index.html` — line-by-line coverage report; `coverage/coverage-summary.json`.
- `.tmp/results/` — trace, screenshot and page snapshot of each failed test
  (`npx playwright show-trace .tmp/results/<test>/trace.zip`).

Useful switches:

- `AXE_REPORT_ONLY=1` — record axe-core violations in `.tmp/axe/*.json` without failing
  (to take stock before fixing).
- `CORVUS_E2E_SNAP=1` — write the accessibility tree of the checked screens to `.tmp/snap/`.
- `CORVUS_E2E_PORT` — port of the test server (default 23000).
- `CORVUS_CONTROL_BIN` — use an already built `corvus-control`.

## Layout

| File | What it covers |
|---|---|
| `tests/fixtures.ts` | coverage collection, the axe-core check (`a11y`), keyboard helpers |
| `tests/00-setup.spec.ts` | first-time setup; saves the administrator's session |
| `tests/10-screens.spec.ts` | every route on a fresh install |
| `tests/20-proxy-hosts.spec.ts` | proxy host form and list, keyboard only |
| `tests/21-traffic-config.spec.ts` | redirections, streams, access queues, rate limits |
| `tests/30-security.spec.ts` | IP lists, security rules, sign-in users, bans, certificates, network, block pages |
| `tests/40-system.spec.ts` | deployments, audit log, alerts, users, SSO, API tokens, retention, backup, import |
| `tests/50-traffic.spec.ts` | dashboard and traffic monitor with data (charts, logs, events) |
| `tests/60-shell.spec.ts` | navigation, languages, themes, narrow screens, sign-in, two-step verification, read-only role |
| `tests/70-gateway-pages.spec.ts` | `gateway/html`: blocked, browser check, error, sign-in, access queue |

The specs run in this order in one worker against one server and build on each other's data.
Statistics that only a running gateway produces (traffic, rule events, alert history) are
answered by the test (`page.route`); everything else is the real API.

## Adding a check

Use the `a11y` fixture after reaching a new state, and prefer role and label locators — a
control that cannot be found by its role and name is a finding in itself:

```ts
import { expect, gotoPage, openDialog, test } from "./fixtures";

test("my screen", async ({ page, a11y }) => {
  await gotoPage(page, "/my-screen");
  await a11y("my-screen");                 // light and dark
  const d = await openDialog(page, "Add thing");
  await a11y("my-screen-dialog");
  await expect(d.getByLabel("Name")).toBeFocused();
});
```
