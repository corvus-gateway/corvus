// Accessibility checks for the built website (site/): homepage and documentation.
//
//   node check.mjs [site-dir]        (default: ../../../site, built by website/build.sh)
//
// What runs, in headless Chromium:
//   1. axe-core (WCAG 2.0 and 2.1, levels A and AA) on every built page, plus the states a
//      static scan misses: each feature tab of the homepage, the mobile menu, the docs in the
//      dark and light schemes, the open search and the mobile navigation drawer.
//   2. Structure of every page: one <h1>, no skipped heading level, <html lang>, alt on images.
//   3. Keyboard: skip link, a visible focus indicator on every tab stop, feature tabs by arrow
//      keys in the order shown, the mobile menu, the docs search (open, type, Escape).
//      Animated screenshots can be paused.
//   4. Reflow at 320 CSS px (the width of 1280 px at 400% zoom), text resized to 200%, and
//      no running animation when the visitor asks for reduced motion.
//
// The process exits with 1 when a check fails. A JSON report is written to report/report.json.
// Environment: A11Y_PORT (default 23100), A11Y_ALL_SCHEMES=1 (scan every docs page in both
// colour schemes instead of a sample).
import { createServer } from 'node:http';
import { readFile, readdir, stat, mkdir, writeFile } from 'node:fs/promises';
import { dirname, extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { AxeBuilder } from '@axe-core/playwright';

const here = dirname(fileURLToPath(import.meta.url));
const siteDir = resolve(process.argv[2] ?? join(here, '../../../site'));
const port = Number(process.env.A11Y_PORT ?? 23100);
const origin = `http://127.0.0.1:${port}`;
const WCAG = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

// Docs pages scanned in every state (both colour schemes, phone width, search, drawer).
const SAMPLE = [
  '/docs/', '/docs/getting-started/install/', '/docs/reference/configuration/',
  '/docs/security/rules/', '/docs/compare/', '/docs/reference/api/',
  '/ko/docs/', '/ko/docs/getting-started/install/', '/ko/docs/reference/configuration/',
  '/zh/docs/', '/zh/docs/getting-started/install/', '/zh/docs/proxy/certificates/',
  '/404.html',
];

const TYPES = {
  '.html': 'text/html; charset=utf-8', '.css': 'text/css', '.js': 'text/javascript',
  '.json': 'application/json', '.svg': 'image/svg+xml', '.png': 'image/png',
  '.jpg': 'image/jpeg', '.webp': 'image/webp', '.woff2': 'font/woff2', '.xml': 'application/xml',
  '.txt': 'text/plain; charset=utf-8', '.ico': 'image/x-icon', '.mp4': 'video/mp4',
};

function serve() {
  const server = createServer(async (req, res) => {
    let path = decodeURIComponent(new URL(req.url, origin).pathname);
    let file = resolve(join(siteDir, path));
    if (!file.startsWith(siteDir)) { res.writeHead(403).end(); return; }
    try {
      if ((await stat(file)).isDirectory()) file = join(file, 'index.html');
      const body = await readFile(file);
      res.writeHead(200, { 'content-type': TYPES[extname(file)] ?? 'application/octet-stream' }).end(body);
    } catch {
      const body = await readFile(join(siteDir, '404.html')).catch(() => 'not found');
      res.writeHead(404, { 'content-type': TYPES['.html'] }).end(body);
    }
  });
  return new Promise((ok) => server.listen(port, '127.0.0.1', () => ok(server)));
}

// Every built page except the redirect stubs for former addresses.
async function pages(dir = siteDir, base = '/') {
  const out = [];
  for (const e of (await readdir(dir, { withFileTypes: true })).sort((a, b) => a.name.localeCompare(b.name))) {
    if (e.isDirectory()) out.push(...await pages(join(dir, e.name), `${base}${e.name}/`));
    else if (e.name === 'index.html' || (base === '/' && e.name === '404.html') || (base === '/docs/' && e.name === '404.html') || (['/ko/docs/', '/zh/docs/'].includes(base) && e.name === '404.html')) {
      const html = await readFile(join(dir, e.name), 'utf8');
      if (/http-equiv=["']?refresh/i.test(html)) continue;
      out.push(e.name === 'index.html' ? base : `${base}${e.name}`);
    }
  }
  return out;
}

const failures = [];
const report = { site: siteDir, started: new Date().toISOString(), scans: [], checks: [] };
const fail = (where, what, detail) => { failures.push({ where, what, detail }); };
const check = (where, what, ok, detail = '') => {
  report.checks.push({ where, what, ok, detail });
  if (!ok) fail(where, what, detail);
};

async function axe(page, where) {
  // Fade-in animations must be over: a half-transparent text is not its final colour.
  await page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished.catch(() => {}))));
  const r = await new AxeBuilder({ page }).withTags(WCAG).analyze();
  const violations = r.violations.map((v) => ({
    id: v.id, impact: v.impact, help: v.help, count: v.nodes.length,
    nodes: v.nodes.slice(0, 5).map((n) => ({ target: n.target.join(' '), summary: (n.failureSummary ?? '').replace(/\s+/g, ' ').slice(0, 300) })),
  }));
  report.scans.push({ where, passes: r.passes.length, incomplete: r.incomplete.map((i) => `${i.id} (${i.nodes.length})`), violations });
  for (const v of violations) fail(where, `axe ${v.id} (${v.impact}, ${v.count} nodes)`, v.nodes.map((n) => `${n.target}: ${n.summary}`).join('\n      '));
}

// One <h1>, no skipped level, a language, alt on every image, and a name on every frame.
async function structure(page, where) {
  const s = await page.evaluate(() => {
    const visible = (e) => { const r = e.getBoundingClientRect(); const c = getComputedStyle(e); return c.visibility !== 'hidden' && c.display !== 'none' && (r.width > 0 || r.height > 0); };
    const hs = [...document.querySelectorAll('h1,h2,h3,h4,h5,h6')].filter((h) => !h.closest('[hidden]'));
    const levels = hs.map((h) => Number(h.tagName[1]));
    const skips = [];
    for (let i = 1; i < levels.length; i++) if (levels[i] > levels[i - 1] + 1) skips.push(`h${levels[i - 1]} "${hs[i - 1].textContent.trim().slice(0, 40)}" → h${levels[i]} "${hs[i].textContent.trim().slice(0, 40)}"`);
    return {
      lang: document.documentElement.lang,
      title: document.title,
      h1: levels.filter((l) => l === 1).length,
      first: levels[0] ?? 0,
      skips,
      noAlt: [...document.querySelectorAll('img:not([alt])')].map((i) => i.getAttribute('src')),
      // A link to the page in another language names that language (WCAG 3.1.2).
      otherLang: [...document.querySelectorAll('a[hreflang]')].filter((a) => a.hreflang !== document.documentElement.lang && a.lang !== a.hreflang).map((a) => a.textContent.trim()),
      vagueLinks: [...document.querySelectorAll('a[href]')].filter(visible)
        .map((a) => (a.getAttribute('aria-label') ?? a.textContent ?? '').trim().toLowerCase())
        .filter((t) => ['here', 'click here', 'this', 'link', 'more', 'read more', '여기', '클릭'].includes(t)),
    };
  });
  const want = where.startsWith('/ko/') ? 'ko' : where.startsWith('/zh/') ? 'zh' : 'en';
  check(where, `html lang is "${want}"`, s.lang === want, `lang="${s.lang}"`);
  check(where, 'page has a title', s.title.trim().length > 0);
  check(where, 'exactly one h1', s.h1 === 1, `${s.h1} h1 elements`);
  check(where, 'headings start at h1', s.first === 1, `first heading is h${s.first}`);
  check(where, 'no skipped heading level', s.skips.length === 0, s.skips.join('; '));
  check(where, 'every img has an alt attribute', s.noAlt.length === 0, s.noAlt.join(', '));
  check(where, 'links to another language carry its lang attribute', s.otherLang.length === 0, s.otherLang.join(', '));
  check(where, 'no vague link text', s.vagueLinks.length === 0, s.vagueLinks.join(', '));
}

// Tab through the page: every stop must be visible in the viewport path and show a focus
// indicator (an outline or a changed box-shadow/background/border compared with unfocused).
async function tabStops(page, where, max = 400) {
  // Lazy images have no size until they load; load them so their links can be measured.
  await page.evaluate(async () => {
    for (const i of document.images) i.loading = 'eager';
    await Promise.all([...document.images].map((i) => i.decode().catch(() => {})));
    document.activeElement?.blur(); window.scrollTo(0, 0);
  });
  const probe = () => page.evaluate(() => {
    const e = document.activeElement;
    if (!e || e === document.body) return null;
    const key = (el) => { const c = getComputedStyle(el); return [c.outlineStyle, c.outlineWidth, c.outlineColor, c.boxShadow, c.backgroundColor, c.borderColor, c.color, c.textDecorationLine].join('|'); };
    // The indicator may be drawn on the element, on its label or the label next to it
    // (visually hidden inputs), or on its parent.
    const targets = [e, ...(e.labels ?? []), e.nextElementSibling, e.parentElement].filter(Boolean);
    const focused = targets.map(key);
    const outlined = targets.some((t) => { const c = getComputedStyle(t); return c.outlineStyle !== 'none' && parseFloat(c.outlineWidth) >= 1 && t.getClientRects().length > 0; });
    const r0 = e.getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    // Visible: a box of some size, inside the width of the page (not parked off-screen).
    const shown = targets.slice(0, -1).map((t) => t.getBoundingClientRect()).some((r) => r.width > 1 && r.height > 1 && r.right > 0 && r.left < vw);
    e.blur();
    const changed = targets.map(key).some((k, i) => k !== focused[i]);
    e.focus({ focusVisible: true });
    return {
      id: e.id || '', tag: e.tagName.toLowerCase(),
      name: (e.getAttribute('aria-label') || e.textContent.trim() || e.querySelector('img')?.alt || e.getAttribute('title') || '').trim().replace(/\s+/g, ' ').slice(0, 50),
      indicator: outlined || changed, shown,
      sig: `${e.tagName}#${e.id}.${e.className}:${e.getAttribute('href') ?? ''}:${e.textContent.trim().slice(0, 30)}`,
    };
  });
  const stops = [];
  for (let i = 0; i < max; i++) {
    await page.keyboard.press('Tab');
    let s = await probe();
    if (s && !s.shown) { await page.waitForTimeout(400); s = await probe(); }   // menus that slide in
    if (!s) { if (stops.length) break; continue; }
    if (stops.length && s.sig === stops[0].sig) break;
    stops.push(s);
  }
  const noIndicator = stops.filter((s) => !s.indicator);
  const hidden = stops.filter((s) => !s.shown);
  check(where, 'keyboard: every tab stop has a visible focus indicator', stops.length > 0 && noIndicator.length === 0,
    `${noIndicator.length} of ${stops.length}: ` + noIndicator.slice(0, 8).map((s) => `<${s.tag}> "${s.name}"`).join(', '));
  check(where, 'keyboard: no tab stop on an invisible or off-screen element', hidden.length === 0,
    `${hidden.length} of ${stops.length}: ` + hidden.slice(0, 8).map((s) => `<${s.tag}#${s.id}> "${s.name}"`).join(', '));
  report.tabStops ??= {};
  report.tabStops[where] = stops.length;
  return stops;
}

async function reflow(page, where) {
  const w = await page.evaluate(() => ({ scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth }));
  check(where, 'reflow: no horizontal scrolling of the page at 320 CSS px', w.scroll <= w.client + 1, `scrollWidth ${w.scroll} > ${w.client}`);
}

// WCAG 1.4.4: text at 200% must not be clipped. Text blocks that hide overflow must still
// fit their content after the root font size doubles.
async function textResize(page, where) {
  const clipped = await page.evaluate(async () => {
    document.documentElement.style.fontSize = '200%';
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    const bad = [];
    for (const e of document.querySelectorAll('main a, main p, main h1, main h2, main h3, main li, main label, main td, main th, header a, footer a')) {
      const c = getComputedStyle(e);
      if (c.display === 'none' || c.visibility === 'hidden' || !e.textContent.trim() || !e.getClientRects().length) continue;
      if (e.offsetWidth <= 2 && e.offsetHeight <= 2) continue;   // visually hidden text for screen readers
      const cuts = (c.overflowX !== 'visible' && e.scrollWidth > e.clientWidth + 2) || (c.overflowY !== 'visible' && e.scrollHeight > e.clientHeight + 2);
      if (cuts && c.overflowX !== 'auto' && c.overflowX !== 'scroll' && c.overflowY !== 'auto' && c.overflowY !== 'scroll') bad.push(`<${e.tagName.toLowerCase()}> "${e.textContent.trim().slice(0, 40)}"`);
    }
    document.documentElement.style.fontSize = '';
    return bad;
  });
  check(where, 'text resized to 200% is not clipped', clipped.length === 0, clipped.slice(0, 8).join(', '));
}

async function reducedMotion(page, where) {
  const n = await page.evaluate(() => document.getAnimations().filter((a) => a.playState === 'running').length);
  check(where, 'prefers-reduced-motion: no running animation', n === 0, `${n} running`);
}

async function landing(browser) {
  // Desktop.
  let ctx = await browser.newContext({ viewport: { width: 1280, height: 900 } });
  let page = await ctx.newPage();
  await page.goto(`${origin}/`);
  await axe(page, '/ [desktop]');

  // Skip link: the first tab stop, visible when focused, moves focus into <main>.
  await page.keyboard.press('Tab');
  const skip = await page.evaluate(() => { const e = document.activeElement; const r = e.getBoundingClientRect(); return { href: e.getAttribute('href'), top: r.top, h: r.height, text: e.textContent.trim() }; });
  check('/', 'keyboard: the first tab stop is the skip link, visible when focused', skip.href === '#main' && skip.top >= 0 && skip.h > 0, JSON.stringify(skip));
  await page.keyboard.press('Enter');
  await page.keyboard.press('Tab');
  check('/', 'keyboard: the skip link moves focus into the main content', await page.evaluate(() => !!document.activeElement.closest('main')));

  // Feature tabs: arrow keys walk the tabs in the order shown; the panel follows.
  const tabs = await page.evaluate(() => [...document.querySelectorAll('.tab-list label')].map((l) => ({ id: l.control?.id ?? l.htmlFor, text: l.textContent.trim().replace(/\s+/g, ' ') })));
  check('/', 'feature tabs: found', tabs.length >= 2, `${tabs.length} tabs`);
  const list = await page.evaluate(() => { const g = document.querySelector('.tab-list')?.closest('[role=radiogroup],fieldset,[role=tablist]') ?? document.querySelector('.tab-list'); return { role: g.getAttribute('role') ?? g.tagName.toLowerCase(), name: g.getAttribute('aria-label') ?? g.getAttribute('aria-labelledby') ?? '' }; });
  check('/', 'feature tabs: the group has a role and a name', ['radiogroup', 'tablist', 'fieldset'].includes(list.role) && list.name !== '', JSON.stringify(list));
  await page.focus(`#${tabs[0].id}`);
  const walked = [tabs[0].id];
  for (let i = 1; i < tabs.length; i++) {
    await page.keyboard.press('ArrowRight');
    walked.push(await page.evaluate(() => document.activeElement.id));
    const st = await page.evaluate(() => {
      const on = document.querySelector('input[name=feature]:checked');
      const shown = [...document.querySelectorAll('.panel')].filter((p) => getComputedStyle(p).display !== 'none').map((p) => p.id);
      return { on: on.id, shown, controls: on.getAttribute('aria-controls') };
    });
    check('/', `feature tabs: "${tabs[i].text}" shows exactly its own panel`, st.shown.length === 1 && st.shown[0] === st.controls, JSON.stringify(st));
    await axe(page, `/ [desktop, tab "${tabs[i].text}"]`);
  }
  check('/', 'feature tabs: arrow keys follow the visual order', walked.join() === tabs.map((t) => t.id).join(), `walked ${walked.join()} · shown ${tabs.map((t) => t.id).join()}`);

  await page.goto(`${origin}/`);
  await structure(page, '/');
  await tabStops(page, '/ [desktop]');

  // The accessibility tree must expose the landmarks and the main heading.
  const tree = await page.locator('body').ariaSnapshot();
  for (const part of ['banner', 'main', 'contentinfo', 'navigation', 'heading', 'radio'])
    check('/', `accessibility tree has ${part}`, tree.includes(`- ${part}`), '');
  report.landingTree = tree.split('\n').slice(0, 400);
  await ctx.close();

  // Phone: reflow, the menu by keyboard, axe with the menu open.
  ctx = await browser.newContext({ viewport: { width: 320, height: 700 } });
  page = await ctx.newPage();
  await page.goto(`${origin}/`);
  await reflow(page, '/ [320px]');
  await axe(page, '/ [320px]');
  await page.focus('details.menu > summary');
  await page.keyboard.press('Enter');
  check('/', 'mobile menu: opens with Enter', await page.evaluate(() => document.querySelector('details.menu').open));
  await axe(page, '/ [320px, menu open]');
  await page.keyboard.press('Tab');
  check('/', 'mobile menu: Tab moves into the menu', await page.evaluate(() => !!document.activeElement.closest('.menu-panel')));
  await page.keyboard.press('Escape');
  const closed = await page.evaluate(() => ({ open: document.querySelector('details.menu').open, back: document.activeElement === document.querySelector('details.menu > summary') }));
  check('/', 'mobile menu: Escape closes it and returns focus to the button', !closed.open && closed.back, JSON.stringify(closed));
  await tabStops(page, '/ [320px]');
  await ctx.close();

  ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' });
  page = await ctx.newPage();
  await page.goto(`${origin}/`);
  await reducedMotion(page, '/');
  await textResize(page, '/');
  await ctx.close();
}

async function docs(browser, all) {
  const everyScheme = process.env.A11Y_ALL_SCHEMES === '1';
  // Every page: light scheme, desktop.
  let ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, colorScheme: 'light' });
  let page = await ctx.newPage();
  for (const p of all.filter((p) => p !== '/')) {
    const res = await page.goto(origin + p);
    if (!p.endsWith('404.html')) check(p, 'page loads', res.status() === 200, `HTTP ${res.status()}`);
    await axe(page, `${p} [light]`);
    await structure(page, p);
  }
  await ctx.close();

  // Dark scheme: the sample, or every page.
  ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, colorScheme: 'dark' });
  page = await ctx.newPage();
  for (const p of (everyScheme ? all.filter((p) => p !== '/') : SAMPLE)) {
    await page.goto(origin + p);
    await axe(page, `${p} [dark]`);
  }
  await ctx.close();

  // Keyboard on two pages per language: skip link, focus indicators, search.
  ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, colorScheme: 'light' });
  page = await ctx.newPage();
  for (const p of ['/docs/', '/docs/getting-started/install/', '/ko/docs/', '/ko/docs/getting-started/install/', '/zh/docs/', '/zh/docs/getting-started/install/']) {
    await page.goto(origin + p);
    await page.keyboard.press('Tab');
    const skip = await page.evaluate(() => { const e = document.activeElement; const r = e.getBoundingClientRect(); return { cls: e.className, href: e.getAttribute('href'), top: r.top, h: r.height }; });
    check(p, 'keyboard: the first tab stop is the skip link, visible when focused', /md-skip/.test(skip.cls) && skip.top >= 0 && skip.h > 0, JSON.stringify(skip));
    await tabStops(page, `${p} [desktop]`);
  }
  for (const p of ['/docs/', '/ko/docs/', '/zh/docs/']) {
    await page.goto(origin + p);
    await page.locator('label.md-search__icon[for="__search"], .md-search__input').first().waitFor({ state: 'attached' });
    await page.keyboard.press('/');   // Material: "/" focuses the search
    const focused = await page.evaluate(() => document.activeElement?.classList.contains('md-search__input'));
    check(p, 'search: "/" moves focus to the search field', focused);
    // Wait for Material's language-specific search worker to accept input.
    await page.waitForFunction(() => {
      const config = JSON.parse(document.querySelector('#__config').textContent);
      return document.querySelector('.md-search-result__meta').textContent.trim() === config.translations['search.result.placeholder'];
    });
    await page.keyboard.type(p.startsWith('/ko/') ? '인증서' : p.startsWith('/zh/') ? '证书' : 'certificate');
    // Playwright inserts non-ASCII characters without the keyup sent by a real keyboard.
    await page.keyboard.press("End");
    await page.locator('.md-search-result__item').first().waitFor({ timeout: 15000 }).catch(() => {});
    const hits = await page.locator('.md-search-result__item').count();
    check(p, 'search: results are listed', hits > 0, `${hits} results`);
    await axe(page, `${p} [search open]`);
    await page.keyboard.press('ArrowDown');
    check(p, 'search: ArrowDown moves focus to the first result', await page.evaluate(() => !!document.activeElement.closest('.md-search-result')));
    await page.keyboard.press('Escape');
    check(p, 'search: Escape closes the search', await page.evaluate(() => !document.querySelector('#__search').checked));
  }
  await ctx.close();

  // Animated screenshots: a pause button, and paused from the start with reduced motion.
  for (const reduced of [false, true]) {
    ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: reduced ? 'reduce' : 'no-preference' });
    page = await ctx.newPage();
    for (const p of ['/docs/', '/ko/docs/', '/zh/docs/']) {
      await page.goto(origin + p, { waitUntil: 'load' });
      const gifs = await page.locator('.md-typeset img[src$=".gif"]').count();
      const buttons = await page.locator('.md-typeset .gif-toggle').count();
      check(p, 'animated images have a pause button', gifs > 0 && gifs === buttons, `${gifs} images, ${buttons} buttons`);
      const state = () => page.evaluate(() => ({ stills: document.querySelectorAll('canvas.gif-still[role=img][aria-label]').length, playing: [...document.querySelectorAll('.md-typeset img[src$=".gif"]')].filter((i) => i.style.display !== 'none').length }));
      if (reduced) {
        const st = await state();
        check(p, 'animated images start paused with prefers-reduced-motion', st.playing === 0 && st.stills === gifs, JSON.stringify(st));
      } else {
        await page.locator('.md-typeset .gif-toggle').first().focus();
        await page.keyboard.press('Enter');
        const paused = await state();
        await page.keyboard.press('Enter');
        const resumed = await state();
        check(p, 'the pause button stops and restarts the animation from the keyboard', paused.stills === 1 && paused.playing === gifs - 1 && resumed.stills === 0 && resumed.playing === gifs, JSON.stringify({ paused, resumed }));
        await page.keyboard.press('Enter');
        await axe(page, `${p} [animation paused]`);
      }
    }
    await ctx.close();
  }

  // Phone width: reflow, the navigation drawer, both schemes.
  for (const scheme of ['light', 'dark']) {
    ctx = await browser.newContext({ viewport: { width: 320, height: 700 }, colorScheme: scheme });
    page = await ctx.newPage();
    for (const p of SAMPLE) {
      await page.goto(origin + p);
      if (scheme === 'light') await reflow(page, `${p} [320px]`);
      await axe(page, `${p} [320px, ${scheme}]`);
    }
    for (const p of ['/docs/getting-started/install/', '/ko/docs/getting-started/install/', '/zh/docs/getting-started/install/']) {
      await page.goto(origin + p);
      const drawerButton = page.locator('label.md-header__button[for="__drawer"]');
      const sem = await drawerButton.evaluate((l) => ({ role: l.getAttribute('role'), tab: l.tabIndex, name: l.getAttribute('aria-label'), expanded: l.getAttribute('aria-expanded') }));
      check(p, `drawer: the menu button is a named, focusable button (${scheme})`, sem.role === 'button' && sem.tab === 0 && !!sem.name && sem.expanded === 'false', JSON.stringify(sem));
      if (scheme === 'light') await tabStops(page, `${p} [320px]`);
      await drawerButton.focus();
      await page.keyboard.press('Enter');
      await page.waitForTimeout(900);
      const open = await page.evaluate(() => ({ checked: document.querySelector('#__drawer').checked, inside: !!document.activeElement.closest('.md-sidebar--primary') && document.activeElement.getBoundingClientRect().left >= 0 && document.activeElement.getBoundingClientRect().width > 0, expanded: document.querySelector('label.md-header__button[for="__drawer"]').getAttribute('aria-expanded') }));
      check(p, `drawer: Enter opens it and moves focus into it (${scheme})`, open.checked && open.inside && open.expanded === 'true', JSON.stringify(open));
      await axe(page, `${p} [320px, ${scheme}, drawer open]`);
      // Inside the open drawer, the next tab stops stay on screen.
      const inDrawer = [];
      for (let i = 0; i < 4; i++) {
        await page.keyboard.press('Tab');
        await page.waitForTimeout(350);
        inDrawer.push(await page.evaluate(() => { const e = document.activeElement; const r = e.getBoundingClientRect(); return { text: e.textContent.trim().slice(0, 24), on: r.width > 0 && r.right > 0 && r.left < innerWidth }; }));
      }
      check(p, `drawer: tab stops inside the open drawer are on screen (${scheme})`, inDrawer.every((s) => s.on), JSON.stringify(inDrawer.filter((s) => !s.on)));
      await page.keyboard.press('Escape');
      await page.waitForTimeout(300);
      const shut = await page.evaluate(() => ({ checked: document.querySelector('#__drawer').checked, back: document.activeElement === document.querySelector('label.md-header__button[for="__drawer"]'), inert: document.querySelector('.md-sidebar--primary').inert }));
      check(p, `drawer: Escape closes it and returns focus to the button (${scheme})`, !shut.checked && shut.back && shut.inert, JSON.stringify(shut));
    }
    await ctx.close();
  }

  ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' });
  page = await ctx.newPage();
  for (const p of ['/docs/getting-started/install/', '/ko/docs/reference/configuration/']) {
    await page.goto(origin + p);
    await page.waitForTimeout(300);
    await reducedMotion(page, p);
    await textResize(page, p);
  }
  await ctx.close();
}

const server = await serve();
const browser = await chromium.launch();
try {
  const all = await pages();
  report.pages = all;
  console.log(`site: ${siteDir} · ${all.length} pages`);
  await landing(browser);
  await docs(browser, all);
} finally {
  await browser.close();
  server.close();
}

report.finished = new Date().toISOString();
report.failures = failures;
await mkdir(join(here, 'report'), { recursive: true });
await writeFile(join(here, 'report/report.json'), JSON.stringify(report, null, 1));

const byRule = {};
for (const s of report.scans) for (const v of s.violations) { byRule[v.id] ??= { scans: 0, nodes: 0 }; byRule[v.id].scans++; byRule[v.id].nodes += v.count; }
const okChecks = report.checks.filter((c) => c.ok).length;
console.log(`axe: ${report.scans.length} scans, ${report.scans.filter((s) => s.violations.length).length} with violations`);
for (const [id, n] of Object.entries(byRule)) console.log(`  ${id}: ${n.nodes} nodes in ${n.scans} scans`);
console.log(`checks: ${okChecks} passed, ${report.checks.length - okChecks} failed`);
if (process.env.GITHUB_STEP_SUMMARY) {
  const { appendFile } = await import('node:fs/promises');
  await appendFile(process.env.GITHUB_STEP_SUMMARY, [
    '### Website accessibility', '',
    `- pages: ${report.pages.length}`,
    `- axe-core scans (WCAG 2.0/2.1 A and AA): ${report.scans.length}, with violations: ${report.scans.filter((s) => s.violations.length).length}`,
    `- keyboard, structure, reflow and motion checks: ${okChecks} passed, ${report.checks.length - okChecks} failed`, '',
  ].join('\n'));
}
if (failures.length) {
  const seen = new Map();
  for (const f of failures) { const k = `${f.what}\n      ${f.detail}`; seen.set(k, [...(seen.get(k) ?? []), f.where]); }
  console.log('\nFAILURES');
  for (const [k, where] of seen) console.log(`  ${k}\n      on ${where.length} page(s): ${where.slice(0, 6).join(', ')}${where.length > 6 ? ', …' : ''}`);
  process.exit(1);
}
console.log('accessibility checks passed');
