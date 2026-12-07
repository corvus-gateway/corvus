# Accessibility of the admin console and the gateway's visitor pages

This document records how the accessibility of Corvus' user interfaces is checked, what the
checks found, what was fixed, and what is still open. It is the evidence for the OpenSSF Best
Practices criterion `accessibility_best_practices`.

Scope:

- the **admin console** (`web/`, a React single-page application served by `corvus-control`),
- the **pages the gateway shows to visitors** of a protected site (`gateway/html/`: blocked,
  browser check, upstream error, sign-in, access queue).

The project website and documentation are covered separately.

Target: [WCAG 2.1](https://www.w3.org/TR/WCAG21/) level A and AA, and the
[WAI-ARIA Authoring Practices](https://www.w3.org/WAI/ARIA/apg/) keyboard patterns for the
widgets the console uses (dialog, menu, tabs, radio group, switch).

## Summary

| | Result |
|---|---|
| Automated rule check (axe-core, WCAG 2.0/2.1 A + AA) | 0 violations at 122 check points in the specs (about 145 states, most of them in light and dark); 222 failing elements across 12 rules were found on the way and fixed |
| Keyboard-only operation, focus order, focus return, visible focus | scripted on every screen type; defects found and fixed (below) |
| Forms: labels, required state, error messages | scripted; defects found and fixed (below) |
| Charts and live-updating data | text alternatives and keyboard access added; live regions limited to what must be announced |
| Colour contrast, light and dark | axe-core on every state in both themes; failures found and fixed, 0 left |
| Reflow (320 px), 200 % zoom, text spacing | scripted on all 23 routes; 16 of 23 routes reflow at 320 px; 7 do not yet (see "Known limitations") |
| Listening test with a screen reader by a person | **not done** — see "Not verified" |

The checks are part of the repository (`web/e2e/`) and run in CI on every pull request
(`console-e2e` job in `.github/workflows/ci.yml`), so a regression fails the build.

## How it is checked

`web/e2e/` is a Playwright suite that drives a real `corvus-control` (console only, fresh
database) in Chromium. It completes first-time setup, creates data through the forms, and
visits every route, form, dialog and menu. See `web/e2e/README.md` for how to run it.

### 1. Rule check with axe-core

`@axe-core/playwright` runs the rules tagged `wcag2a`, `wcag2aa`, `wcag21a` and `wcag21aa` on
each state listed below, in the light and in the dark theme. Any violation fails the test; no
rule is disabled and no element is excluded.

States checked (about 145 in total, most of them in both themes):

- all 23 routes on a fresh install (empty states) and again with data (lists, tables, cards);
- first-time setup, sign-in (plain, wrong password, options open, SSO error, SSO button),
  two-step verification (set-up sheet, recovery codes, code entry, recovery code entry);
- every add/edit sheet: proxy host (including "serve a page", sign-in options, under-attack
  mode, certificate request fields), redirection, stream, access queue, rate limit, IP list,
  security rule (builder and expression), sign-in user and group, ban, certificate (upload,
  request), alert channel, console user, API token, block and error page editor;
- confirmation dialogs, row menus, the user menu, the collapsed sidebar, the mobile drawer;
- validation and server error states of the forms;
- dashboard and traffic monitor with traffic data, request log with an opened row, events;
- one screen in each of the eight languages; a form in Korean;
- a failed page (error boundary) and the "server unreachable" screen;
- the read-only (viewer) role;
- narrow screens (375 px and 320 px);
- the gateway's pages: blocked, error, browser check, sign-in in all its states (user name and
  password, PIN, code, enrolment with QR code, signed in, unavailable, each error), access
  queue (waiting, busy, preview), using `prefers-color-scheme` for light and dark.

Statistics that only a running gateway produces (traffic, rule events, alert history) are
supplied by the test through `page.route`; everything else is the real server.

### 2. Checks axe-core cannot do

axe-core finds roughly the machine-detectable third of WCAG problems. The suite therefore also
scripts the things a tester would do by hand:

| Check | How | Where |
|---|---|---|
| Keyboard-only completion of a task | setup, adding and editing a proxy host, row menus, deleting — without the mouse | `00-setup`, `20-proxy-hosts` |
| Focus moves into a dialog, stays inside (25 × Tab), Escape closes, focus returns to the opener. The new API token window and the recovery-codes step of two-step setup cannot be closed with Escape or an outside click; only their "I've saved it" / "I've saved them" button closes them | `checkDialogKeyboard` | sheets, modals, drawer |
| Skip link is the first stop and moves focus to the content | Tab, Enter, Tab | `60-shell` |
| Tab order follows the visual order; every stop shows a focus indicator (outline or ring) | computed style of each focused element | `60-shell`, `70-gateway-pages` |
| Menus: arrow keys, Enter, Escape, focus returns | `rowAction`, user menu | all lists |
| Tabs: Left/Right/Home/End, `aria-selected` | | traffic, security rules, alerts |
| Radio groups: one tab stop, arrow keys move and select, wrap | | streams, hosts, certificates |
| Sortable columns: a button, `aria-sort` | | lists |
| Fields have a programmatic label; required state is exposed | role + name locators; `aria-required` | all forms |
| Errors: text (not colour alone), `role="alert"`, tied to the field with `aria-describedby`, `aria-invalid`, focus moves to the first invalid field | | `20-proxy-hosts`, `40-system`, `70-gateway-pages` |
| Charts have a text alternative with the numbers and can be read with the arrow keys | accessible name, live region text | `50-traffic` |
| Auto-refreshing data does not move focus and is not announced on every refresh | fake clock, 30 s of polling | `50-traffic` |
| The access queue page announces the place in line at most every 30 s | MutationObserver on the live region | `70-gateway-pages` |
| `<html lang>` follows the chosen language (console, gateway pages) | | `60-shell`, `70-gateway-pages` |
| Reflow: no horizontal scrolling at 320 CSS px (WCAG 1.4.10) | all 23 routes + a form + the gateway pages; 7 routes are listed exceptions | `60-shell`, `70-gateway-pages` |
| 200 % zoom (WCAG 1.4.4) and text spacing (WCAG 1.4.12) | viewport 640 px; injected spacing CSS | `60-shell` |
| Motion | `prefers-reduced-motion` turns animations off (`web/src/index.css`, `gateway/html/wait.html`) | code review |

### 3. Accessibility tree review

With `CORVUS_E2E_SNAP=1` the suite writes the accessibility tree (roles, names, states) of each
checked state to `web/e2e/.tmp/snap/`. These snapshots were read screen by screen while
writing the specs: this is what a screen reader is given, and it is how the missing names and
states listed below were found. The specs locate controls by role and accessible name, so a
control that loses its name fails a test.

## Findings and fixes

### Found by axe-core

Counts are failing elements at the first measurement of each group of states (the same defect
on a shared element counts once per state it appears in). After the fixes every rule is at 0.

| Rule (impact) | Before | After | What it was | Fix |
|---|---:|---:|---|---|
| `label-content-name-mismatch` (serious) | 46 | 0 | user menu button: its `aria-label` ("User menu") did not contain the visible name (WCAG 2.5.3); on every screen in both themes | the name comes from the button's content ("User menu: Ada Admin"); the avatar letter is decoration |
| `svg-img-alt` (serious) | 4 | 0 | dashboard and traffic charts without a text alternative | `role="img"` with a name carrying the numbers (see below) |
| `label` (critical) | 4 | 0 | two file inputs (managed rule bundle and signature) and the HTML editor of the block page without a label | `aria-label`; `Field` names its control |
| `color-contrast` (serious) | 62 | 0 | console (41): "ok" badge 3.98:1, info badge on hovered menu item 4.2:1, subtle text on hovered item 4.46:1, line numbers of the configuration viewer 2.73:1, status code inside the "block" badge 4.22:1, text on a disabled alert channel card (80 % opacity) 3.76:1. Gateway pages (21): white button text on the light-violet accent in the dark scheme 1.99:1, subtle labels of the access queue 2.88:1, status pills 4.48:1 | colour tokens darkened / lightened (`web/src/index.css`: `--fg-subtle`, `--brand`, `--info`, `--ok`, `--danger`), opacity removed, gateway page variables adjusted, `--on-acc` for button text |
| `aria-conditional-attr` (serious) | 48 | 0 | `aria-expanded` on table rows (request log, alert history) | the row has a real button with `aria-expanded` (`RowButton`) |
| `aria-hidden-focus` (serious) | 3 | 0 | an open menu hid the page (`aria-hidden`) while its controls stayed focusable | menus are not modal |
| `aria-required-children` / `aria-required-parent` (critical) | 26 | 0 | template list: `listbox` > `li` > `option` | the `li` is presentational |
| `listitem` (serious) | 24 | 0 | same list: `li` inside a `listbox` | same fix |
| `scrollable-region-focusable` (serious) | 2 | 0 | wide table scrolling sideways could not be scrolled with the keyboard | the scroll container is focusable while it scrolls |
| `link-in-text-block` (serious) | 1 | 0 | link inside a sentence told apart by colour only | underlined |
| `aria-progressbar-name` (serious) | 2 | 0 | access queue progress bar without a name | named by "People ahead of you", with a value text |
| **Total** | **222** | **0** | | |

The `label-content-name-mismatch` count is from the 23 empty screens only; the same button was
reported again on every populated state (112 more reports of the same element) and is not
counted twice here.

### Found by the scripted keyboard and structure checks

| Finding | WCAG | Fix |
|---|---|---|
| After closing any sheet, modal or the mobile drawer, focus dropped to `<body>`: a keyboard user started again from the top of the page | 2.4.3 Focus Order | `useReturnFocus` in `web/src/components/ui/overlay.tsx`: focus returns to the control that opened it (for a row menu item: the menu button), or to the main region if that control is gone |
| Escape in an open combobox (IP lists, hosts, groups) inside a form also asked to discard the whole form | 2.1.1 Keyboard | Escape closes only the list (`keepOpenForPopup` in `web/src/lib/dialogDismiss.ts`) |
| A menu puts focus back on its button a moment after it closes, even when the user has already moved on: opening the next row's menu right away moved focus back to the previous row's button, and the new menu closed again | 2.4.3 Focus Order, 2.1.1 Keyboard | focus goes back to the menu button only when it was lost with the menu (`returnFocusIfLost` in `web/src/components/ui/overlay.tsx`); the same for sheets and modals (`useReturnFocus`) |
| Escape pressed in a form right after "Keep editing" did nothing: the form takes Escape again only once it is the top layer, a render later | 2.1.1 Keyboard | Escape that no layer took closes the dialog that has focus (`escapeNotTaken` in `web/src/lib/dialogDismiss.ts`) |
| Two-step verification set-up: after a wrong code the boxes kept it, the box that had focus was disabled during the check so focus was lost, and typing a digit a box already held did not move on to the next box | 2.1.1 Keyboard, 3.3.1 Error Identification | a rejected code is cleared and focus returns to the first box; typing the same digit moves on (`CodeInput` in `web/src/pages/Auth.tsx`) |
| Copy (domain, IP, token, redirect URI): where the browser refused the Clipboard API, or on a console served over plain HTTP, the fallback selected a hidden field to copy from. That took focus away from wherever the user was when the refusal came back, closing a menu they had just opened from the keyboard; on plain HTTP it closed the row menu without returning focus to its button | 2.4.3 Focus Order, 2.1.1 Keyboard | the fallback writes through the copy event and selects nothing, so focus stays where it is (`copyText` in `web/src/lib/clipboard.ts`) |
| The status filter of the request log was named "Status when limited" (a label of another form) | 2.4.6 Headings and Labels | named "Status" |
| Radio groups (segmented controls, challenge type cards, rule connectors, channel types) made every option a tab stop and ignored the arrow keys | 2.1.1 Keyboard, 4.1.2 (APG radio group) | roving tabindex and arrow keys (`radioKeys` in `web/src/components/ui/form.tsx`, `nextRadioIndex` in `web/src/lib/tabs.ts`) |
| Traffic and latency charts were SVG drawings without a role or name; values were only reachable by hovering | 1.1.1 Non-text Content, 2.1.1 Keyboard | `role="img"` with a name that states the period and each series' latest and highest value; focusable; Left/Right/Home/End move the crosshair and the value under it is announced through a polite live region (`web/src/components/charts.tsx`) |
| Required fields were marked only with a visual `*` hidden from assistive technology | 1.3.1 Info and Relationships, 3.3.2 Labels or Instructions | `aria-required` on the control (`Field` in `web/src/components/ui/form.tsx`) |
| Controls inside a `Field` without an `id` (update URL, some selects) had a visible label that was not associated | 1.3.1, 4.1.2 Name, Role, Value | the control is named by the field's label (`aria-labelledby`) |
| "Remove" buttons of tag and picker chips had an English-only name in every language | 3.1.2 Language of Parts | translated (`removeItem`) |
| The six boxes of the verification code were named "1/6" … "6/6"; the QR code's text alternative was English only | 1.1.1, 2.4.6 | "Digit 1 of 6"; translated alternative |
| Navigation groups ("Traffic", "Security", …) were plain text between lists | 1.3.1 | each list is named by its group heading |
| Gateway access queue page: the whole card was a live region and one line of it changed every second, so a screen reader announced continuously | 4.1.3 Status Messages | one polite status line that states the place in line when it is first known, when it changed (at most every 30 s), and at once when the turn comes or the connection is in trouble; the progress bar is named and has a value text |
| Gateway sign-in page: the error after a failed attempt was not tied to the field; a `<label>` labelled nothing | 3.3.1 Error Identification, 1.3.1 | the visible error describes the field that receives focus; the key is a named group |

## Not verified

- **No listening test with a screen reader was done by a person.** Everything above was
  checked by scripts and by reading the accessibility tree. That shows that names, roles,
  states and announcements exist and are correct in the tree; it does not show how they sound
  in NVDA, JAWS, VoiceOver or TalkBack, in which order a user meets them, or whether the wording
  is understandable. This needs a person (see "Manual test plan").
- Browsers other than Chromium (Firefox, Safari) and mobile assistive technology.
- High-contrast / forced-colours mode and screen magnifiers.
- Speech input and switch access.
- Cognitive aspects: clarity of wording, error recovery, time needed for a task.

## Known limitations

These are known and not fixed yet. The first is enforced as a list of exceptions in
`web/e2e/tests/60-shell.spec.ts` (`REFLOW_OPEN`), so it cannot grow unnoticed.

- **Reflow at 320 px (WCAG 1.4.10) fails on 7 of 23 routes.** On `/`, `/rate-limits`,
  `/security-rules`, `/certificates`, `/audit`, `/users` and `/settings/retention` the content
  is 2–177 px wider than a 320 px viewport, and because the main region does not scroll
  sideways, that part is cut off (on the dashboard: the right-hand values of the "System
  health" card and two "View all" links). At 375 px and wider this was not seen.
- **The header at 320 px while the gateway or the cache database is down**: the two problem
  pills push the user menu about 157 px off screen. With no problem to show the header fits.
  (The console under test runs without a gateway, so the test always sees this case; the
  header is therefore not part of the enforced reflow check yet.)
- Table rows that react to a click anywhere (request log, alert history, hosts on the traffic
  page) offer the same action as a button in the row; the row itself is a pointer shortcut.
- Completed steps of the certificate wizard are marked with a check icon and the hidden word
  "done"; the wizard does not announce the step change itself.
- `prefers-reduced-motion` is honoured by CSS; this was not measured.
- The custom block and error pages an administrator writes are the administrator's own HTML
  and are not checked.

## Manual test plan (for a person with a screen reader)

About one hour with NVDA + Firefox or VoiceOver + Safari. Record results in an issue labelled
`accessibility`.

1. Sign in; turn on two-step verification on the account page; sign out and in again.
2. Add a proxy host with a certificate request; make a mistake (empty domain) and recover.
3. Open the row menu of a host, disable and delete it.
4. Read the dashboard: are the KPI tiles, the chart summary and the alert list understandable
   in the order they are read? Read chart values with the arrow keys.
5. Traffic monitor: switch tabs, filter the request log, open a row.
6. Security rule: build a rule with two conditions, reorder rules.
7. Switch the console to another language and repeat step 2.
8. Visitor pages: access queue (`/__corvus/wr/<name>?preview=1`), sign-in page, blocked page.

## Reporting a problem

Accessibility problems are bugs: open an issue at
<https://github.com/corvus-gateway/corvus/issues> and say which screen, which assistive
technology and browser, and what happened.
