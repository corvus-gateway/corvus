# Accessibility of the project website

Audit of 2026-12-02/03. It covers the public website **corvusgateway.org** (the homepage and the
documentation in English and Korean, built from `website/`) and the repository front page
(`README.md` and its translations). The admin console is covered by its own report.

The target is WCAG 2.1 level A and AA.

## Scope

| Part | Source | What was checked |
|---|---|---|
| Homepage `/` | `website/landing/` | Desktop (1280 px) and phone (320 px) widths; each of the seven feature tabs; the phone menu closed and open. The page has one (dark) colour scheme |
| Documentation `/docs/`, `/ko/docs/` | `website/en/`, `website/ko/`, MkDocs Material 9.8.2 with `website/overrides/` | All 94 pages (47 per language, including the 404 page) in the light and the dark scheme; a sample of 10 pages at 320 px in both schemes; the search open with results; the navigation drawer open; an animated image paused |
| Site 404 page | `/404.html` | As a documentation page |
| Repository front page | `README.md`, `docs/readme/README_*.md` | Read by hand: image alt texts, heading order, link texts |

Redirect stubs for former addresses (90 pages with only a `meta refresh`) are not scanned.

## Method

**Automated, on every page.** `website/tools/a11y/check.mjs` serves the built site and drives
headless Chromium (Playwright 1.65.2) with axe-core 4.14.1, rule tags `wcag2a`, `wcag2aa`,
`wcag21a`, `wcag21aa`. Every page is also checked for: `<html lang>` (`en` or `ko`), a title,
exactly one `<h1>`, no skipped heading level, an `alt` attribute on every image, a `lang`
attribute on links to the other language, no vague link text ("here", "click here").

**Scripted keyboard checks** (real key presses in the browser, no mouse):

- The first tab stop is a skip link that becomes visible and moves focus to the main content.
- The whole tab sequence of the homepage (49 stops at 1280 px, 14 at 320 px) and of four
  documentation pages (58 to 68 stops at 1280 px, 38 at 320 px): every stop must be on screen and
  must show a focus indicator (an outline, or a changed colour, border or shadow).
- Homepage feature tabs: a named radio group; the arrow keys walk the tabs in the order shown,
  and each tab shows exactly the panel it names.
- Homepage phone menu: Enter opens it, Tab moves into it, Escape closes it and returns focus.
- Documentation search: `/` moves focus to the field, results appear, Arrow Down moves into
  them, Escape closes.
- Documentation navigation drawer (below 1220 px, which is also a desktop browser zoomed to
  400%): the menu button is focusable and named, Enter opens the drawer and moves focus into it,
  the next tab stops are on screen, Escape closes it and returns focus; while closed, its links
  are not tab stops.
- Animated image on the documentation home: a pause button, operable from the keyboard.

**Zoom and motion.** No horizontal scrolling of the page at 320 CSS px (1280 px at 400% zoom) on
the homepage and the 10 sample pages; text set to 200% is not clipped; with
`prefers-reduced-motion: reduce` no animation runs and animated images start paused.

**Contrast on gradients.** axe-core cannot judge text on a gradient or pseudo-element background,
which is most of the homepage. `website/tools/a11y/contrast.mjs` renders each of the 208 text
elements of the homepage (all seven tab panels, at 1280 px and 375 px) with and without its
text and compares the glyph pixels with the background pixels behind them.

**By hand.** The accessibility tree of the homepage (landmarks, headings, names of links,
images and controls) was read as a text snapshot. Alt texts of the 42 documentation images per
language and of the README images were read.

**Not done: no session with a screen reader** (NVDA, JAWS, VoiceOver, Orca or TalkBack) and no
test with real users of assistive technology. Names, roles and states were verified through the
browser's accessibility tree only. Browsers other than Chromium were not run.

## Results

First run, before any change (140 scans: every page in the light scheme, a sample in the dark
scheme and at 320 px):

| axe-core rule | WCAG | Nodes | Scans | Where |
|---|---|---|---|---|
| `link-in-text-block` | 1.4.1 | 927 | 134 | Links in running text told apart by colour only (docs, one on the homepage) |
| `color-contrast` | 1.4.3 | 156 | 32 | Docs: comments and names in code blocks (4.47:1), tokens on highlighted lines (4.07 to 4.37), links on dark code (4.23), search result details and highlights (3.41 to 4.41). Homepage: the platform names (4.23) |
| `label-content-name-mismatch` | 2.5.3 | 9 | 9 | Homepage video card: `aria-label` different from the visible text |
| `scrollable-region-focusable` | 2.1.1 | 4 | 2 | Homepage code blocks scroll sideways at 320 px but could not be focused |

Scanning every page in the dark scheme later added 34 `color-contrast` nodes in 16 scans (code
tokens of the theme's dark palette at 4.09 to 4.48, drawer section titles at 4.05 to 4.41).

Found by the keyboard checks and by hand:

| # | Defect | WCAG |
|---|---|---|
| 1 | Homepage feature tabs: the arrow keys moved through the tabs in a different order than shown (the third tab was reached last); the group had no role or name | 2.4.3, 4.1.2 |
| 2 | Homepage phone menu did not close with Escape | 2.1.1 (usability) |
| 3 | Docs, narrow screens and 400% zoom: the menu button could not be reached from the keyboard, and Tab went through about 60 links of the closed, off-screen drawer with no visible focus | 2.1.1, 2.4.3, 2.4.7 |
| 4 | Docs: no focus indicator on the language links and the search field | 2.4.7 |
| 5 | Docs: the results box of the closed search was a tab stop of no size | 2.4.7 |
| 6 | Docs home: an animated GIF that loops without a way to pause it | 2.2.2 |
| 7 | Docs: the link to the other language had no `lang` attribute | 3.1.2 |
| 8 | Docs: no handling of `prefers-reduced-motion` | 2.3.3 (AAA) |
| 9 | README (all 8 languages): 12 badge images without alt text, 7 of them the only content of a link; no level-1 heading, the first heading was level 3 | 1.1.1, 2.4.4, 1.3.1 |
| 10 | Homepage footer: the badge alt text stated a level ("passing") that changes over time | 1.1.1 |

All of them are fixed in the same change:

- Homepage (`website/landing/`): the radios of the feature tabs sit inside their labels in the
  order shown, in a `radiogroup` named "Features", each with `aria-controls`; a small script
  closes the phone menu on Escape; code blocks are focusable; platform names, code comments and
  the panel subtitle have more contrast; the comparison link is underlined; the video card is
  named by its visible text.
- Documentation (`website/en|ko/assets/extra.css`, `a11y.js`, `overrides/partials/alternate.html`):
  links in text are underlined; code, search and drawer colours are raised above 4.5:1 in both
  schemes; focus outlines on the language links and the search field; the drawer button is a
  real button and the closed drawer is `inert`; a pause button for animated images; reduced
  motion; `lang` on language links.
- README: alt texts on all badges, the logo is the level-1 heading, the tagline is plain text.

Final run (2026-12-02 15:30 UTC, `A11Y_ALL_SCHEMES=1`): **96 pages, 227 axe-core scans, 0
violations; 949 keyboard, structure, reflow and motion checks passed, 0 failed.** Homepage
contrast audit: the lowest measured ratio is 4.40 (white on the blue buttons; this pixel
measurement reads about 15% below the ratio of the nominal colours, which is 5.17:1), so every
text meets 4.5:1.

## Remaining limitations

- **No screen-reader session**, as said above. This is the main gap of this audit.
- **Theme behaviour without JavaScript.** The drawer and pause-button fixes are scripts. With
  JavaScript off, the documentation behaves as the Material theme does: on narrow screens the
  navigation drawer cannot be opened from the keyboard (the table of contents and in-page links
  still work), and the animated image plays.
- **Hover and focus colours** are not measured by axe-core. The button hover colour was set by
  hand; other hover states come from the theme.
- **Third-party theme.** The fixes sit on top of Material for MkDocs 9.8.2 and rely on its class
  names; a theme update can change them. The CI check is there to catch that. The theme's
  nested navigation levels inside the drawer are toggled with labels and checkboxes, which a
  screen reader announces as checkboxes rather than as expandable sections.
- **README on GitHub.** The demo GIF in the README loops and cannot be given a pause control
  there; GitHub users can turn off animated images in their accessibility settings. Badge
  images are served by third parties (shields.io, bestpractices.dev, scorecard.dev) and their
  inner contrast is not under the project's control; each has an alt text.
- **Screenshots** show the console in English (or Korean) at a fixed size; the text inside them
  is described by the alt text and the surrounding prose, not transcribed.
- **External pages** linked from the site (GitHub, YouTube) are outside the audit. The intro
  video on YouTube was not checked for captions.

## Run it again

```sh
pip install --require-hashes -r website/requirements.txt
sh website/build.sh                    # builds site/
website/tools/a11y/run.sh              # the checks, in the Playwright container (needs Docker)
A11Y_ALL_SCHEMES=1 website/tools/a11y/run.sh   # every docs page in both colour schemes, as CI does
```

Without Docker: `cd website/tools/a11y && npm ci && npx playwright install chromium && node check.mjs`.
A JSON report with every scan and check is written to `website/tools/a11y/report/report.json`.
The homepage contrast audit is `node contrast.mjs` in the same folder.

CI runs the checks on every pull request and push that touches `website/` (job `accessibility`
in `.github/workflows/docs.yml`), on every page in both colour schemes, and fails on any
violation.
