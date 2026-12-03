// The pages the gateway itself shows to visitors of a protected site (gateway/html): blocked,
// browser check, upstream error, sign-in and the access queue. They are static templates, so
// they are served here with the placeholders filled in the way the gateway fills them, and
// checked like the console: axe-core in both colour schemes, keyboard, language, reflow.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";
import { expect, focused, test } from "./fixtures";

const dir = fileURLToPath(new URL("../../../gateway/html/", import.meta.url));
const QR = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGP4DwABAQEAG7buVgAAAABJRU5ErkJggg==";
const base: Record<string, string> = {
  STATUS: "403", RID: "9f2c4b7a1d3e5f60", IP: "203.0.113.7", TIME: "2026-12-02T12:00:00Z", HOST: "app.example.com", MODE: "users", STEP: "",
  CSRF: "csrf-token", RETURN: "/orders?page=2", ERROR: "", QR: "", KEY: "", USER: "", TOKEN: "a.b.c.d.e.f.g.h.nonce123.j", STATE: "signin", RETRY: "30", BITS: "4",
};

function render(file: string, vars: Record<string, string> = {}) {
  const v = { ...base, ...vars };
  return readFileSync(dir + file, "utf8").replace(/\{\{([A-Z]+)\}\}/g, (_, k: string) => v[k] ?? "");
}

/** Serves a template at /__gw/<name> (same origin as the console; the console is not involved). */
async function serve(page: Page, file: string, vars: Record<string, string> = {}, path = `/__gw/${file}`) {
  await page.route(`**${path.split("?")[0]}*`, (r) => r.fulfill({ contentType: "text/html; charset=utf-8", body: render(file, vars) }));
  await page.goto(path);
}

async function basics(page: Page) {
  await expect(page.locator("h1")).toHaveCount(1);
  await expect(page.locator("h1")).not.toBeEmpty();
  await expect(page.getByRole("main")).toHaveCount(1);
  expect(await page.title()).not.toBe("");
  expect(await page.locator("html").getAttribute("lang")).toBeTruthy();
  expect(await page.locator('meta[name="viewport"]').getAttribute("content"), "zoom is not disabled").not.toMatch(/user-scalable\s*=\s*no|maximum-scale\s*=\s*1(\D|$)/);
}

/** WCAG 1.4.10: at 320 CSS px wide nothing needs horizontal scrolling. */
async function reflow(page: Page) {
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: 320, height: 640 });
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, "no horizontal scrolling at 320px").toBeLessThanOrEqual(1);
  await page.setViewportSize(size);
}

/** Every interactive control is reached with Tab and shows a focus indicator. */
async function tabStops(page: Page, expected: number) {
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  const seen = new Set<string>();
  for (let i = 0; i < expected + 2; i++) {
    await page.keyboard.press("Tab");
    const f = await focused(page);
    if (f.tag === "body") continue;
    expect(f.visibleIndicator, `focus indicator on <${f.tag}> ${f.name}`).toBe(true);
    seen.add(await page.evaluate(() => { const e = document.activeElement!; return `${e.tagName}#${e.id}.${e.getAttribute("name") ?? ""}.${e.textContent?.trim().slice(0, 20)}`; }));
  }
  expect(seen.size, "controls reachable with Tab").toBe(expected);
}

test.describe("gateway pages", () => {
  test("blocked page", async ({ page, a11y }) => {
    await serve(page, "blocked.html");
    await basics(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Access denied");
    await expect(page.getByRole("main")).toContainText("9f2c4b7a1d3e5f60");
    await a11y("gateway-blocked", { media: true });
    await reflow(page);
  });

  test("upstream error page", async ({ page, a11y }) => {
    await serve(page, "error.html", { STATUS: "502" });
    await basics(page);
    await expect(page.getByRole("link", { name: "Try again" })).toBeVisible();
    await a11y("gateway-error", { media: true });
    await tabStops(page, 1);
    await reflow(page);
  });

  test("browser check: progress is announced, the page continues by itself", async ({ page, a11y }) => {
    let posted = "";
    await page.route("**/__corvus/challenge/verify", (r) => { posted = r.request().postData() ?? ""; return r.fulfill({ contentType: "text/html", body: "<!doctype html><html lang=en><title>ok</title><main><h1>ok</h1></main>" }); });
    // 30 bits: does not finish during the check, so the waiting state is what axe sees
    await serve(page, "challenge.html", { MODE: "js", BITS: "30" });
    await basics(page);
    const status = page.getByRole("status");
    await expect(status).toHaveText("Verifying…");
    await a11y("gateway-challenge", { media: true });
    await reflow(page);
    // an easy puzzle: solved, announced and submitted without user action
    await page.unroute("**/__gw/challenge.html*");
    await serve(page, "challenge.html", { MODE: "js", BITS: "4" });
    await expect(page.getByRole("heading", { name: "ok" })).toBeVisible();
    expect(posted).toMatch(/c=\d+/);
    // cookie-only mode
    await page.unroute("**/__gw/challenge.html*");
    await serve(page, "challenge.html", { MODE: "cookie", BITS: "0" });
    await expect(page.getByRole("heading", { name: "ok" })).toBeVisible();
  });

  test("sign-in page: every state, labels, errors, keyboard", async ({ page, a11y }) => {
    await serve(page, "login.html", { MODE: "users", STATE: "signin" });
    await basics(page);
    await expect(page.getByLabel("User name")).toBeFocused(); // first empty field
    await expect(page.getByLabel("Password", { exact: true })).toHaveAttribute("autocomplete", "current-password");
    await expect(page.getByLabel("User name")).toHaveAttribute("autocomplete", "username");
    await a11y("gateway-login-users", { media: true });
    await tabStops(page, 3);
    await reflow(page);

    // a failed attempt: the message is in the page as an alert and the user name is kept
    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "signin", ERROR: "fail", USER: "alice" });
    await expect(page.getByRole("alert")).toHaveText("The sign-in details are not correct.");
    await expect(page.getByLabel("Password", { exact: true })).toBeFocused();
    await expect(page.getByLabel("Password", { exact: true }), "the error is tied to the field").toHaveAccessibleDescription(/not correct/);
    await a11y("gateway-login-error", { media: true });

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "signin", ERROR: "limited", RETRY: "30" });
    await expect(page.getByRole("alert")).toHaveText(/try again in 30 seconds/);

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "pin", STATE: "signin" });
    await expect(page.getByLabel("PIN or password")).toBeFocused();
    await a11y("gateway-login-pin", { media: true });
    await tabStops(page, 2);

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "totp", STEP: "step-token", ERROR: "code" });
    await expect(page.locator("#t-code")).toBeFocused();
    await expect(page.locator("#t-code")).toHaveAccessibleName("Code");
    await expect(page.locator("#t-code")).toHaveAttribute("autocomplete", "one-time-code");
    await expect(page.getByRole("alert")).toHaveText(/code is not correct/);
    await a11y("gateway-login-totp", { media: true });

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "enroll", STEP: "step-token", QR, KEY: "JBSWY3DPEHPK3PXP" });
    await expect(page.getByRole("img", { name: "QR code" })).toBeVisible();
    await expect(page.getByRole("main")).toContainText("JBSWY3DPEHPK3PXP"); // the key is there as text for those who cannot scan
    await a11y("gateway-login-enroll", { media: true });
    await reflow(page);

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "signedin" });
    await expect(page.getByRole("link", { name: "Continue" })).toHaveAttribute("href", "/orders?page=2");
    await a11y("gateway-login-signedin", { media: true });
    await tabStops(page, 2);

    await page.unroute("**/__gw/login.html*");
    await serve(page, "login.html", { MODE: "users", STATE: "unavailable", ERROR: "unavailable" });
    await expect(page.getByRole("alert")).toHaveText(/not possible right now/);
    await a11y("gateway-login-unavailable", { media: true });
  });

  test("access queue: place in line is exposed as text and announced without flooding", async ({ page, a11y }) => {
    let rank = 40;
    let state: "waiting" | "active" | "full" | "error" = "waiting";
    await page.route("**/__corvus/wr/main-sale/status", (r) => {
      if (state === "error") return r.fulfill({ status: 500, body: "" });
      if (state === "full") return r.fulfill({ status: 503, json: { status: "full", retry_after: 1 } });
      if (state === "active") return r.fulfill({ json: { status: "active", waiting: 3 } });
      rank = Math.max(1, rank - 7);
      return r.fulfill({ json: { status: "waiting", rank, ticket: 1342, waiting: 120, poll: 1 } });
    });
    await page.route("**/orders*", (r) => r.fulfill({ contentType: "text/html", body: "<!doctype html><html lang=en><title>shop</title><main><h1>shop</h1></main>" }));
    await serve(page, "wait.html", {}, "/__gw/wr/main-sale?r=%2Forders%3Fpage%3D2");
    await basics(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(/queue|line/i);
    const bar = page.getByRole("progressbar");
    await expect(bar).toHaveAccessibleName(/.+/);
    await expect(bar).toHaveAttribute("aria-valuenow", /\d+/);
    await expect(page.getByLabel(/Language/)).toBeVisible();
    await a11y("gateway-wait", { media: true });
    await tabStops(page, 1);
    await reflow(page);

    // The visible numbers refresh every second or two; a screen reader hears the place in
    // line from one polite region, not every tick of "updated N seconds ago".
    const live = page.locator("[aria-live]");
    await expect(live).toHaveCount(1);
    await expect(live).toHaveText(/ahead|front/i);
    const said: string[] = await page.evaluate(() => new Promise((resolve) => {
      const out: string[] = [];
      const el = document.querySelector("[aria-live]")!;
      new MutationObserver(() => out.push(el.textContent ?? "")).observe(el, { childList: true, characterData: true, subtree: true });
      setTimeout(() => resolve(out), 4500);
    }));
    expect(said.length, `announcements in 4.5 s: ${JSON.stringify(said)}`).toBeLessThanOrEqual(2);
    expect(await page.locator("#updated").evaluate((e) => !!e.closest("[aria-live]")), "the ticking timestamp is outside the live region").toBe(false);

    // languages: picker changes <html lang> and the texts
    await page.getByLabel(/Language/).selectOption("ko");
    await expect(page.locator("html")).toHaveAttribute("lang", "ko");
    await a11y("gateway-wait-ko", { media: true, themes: ["light"] });
    await page.getByLabel(/Language/).selectOption("zh");
    await expect(page.locator("html")).toHaveAttribute("lang", "zh-CN");
    await page.getByLabel(/Language/).selectOption("en");

    // busy / connection trouble are shown in the note band (text, not colour alone)
    state = "full";
    await expect(page.locator("#band")).toHaveClass(/warn/);
    await expect(page.locator("#note")).not.toBeEmpty();
    await a11y("gateway-wait-busy", { media: true });
    state = "error";
    await expect(page.locator("#note")).toHaveText(/connect|retry|again/i);
    // the turn comes: announced, then forwarded to where the visitor was going
    state = "active";
    await expect(page.getByRole("heading", { name: "shop" })).toBeVisible({ timeout: 30_000 });
  });

  test("access queue preview and the pages in the browser's language", async ({ page, browser, a11y }) => {
    await serve(page, "wait.html", {}, "/__gw/wr/demo?preview=1&lang=de");
    await expect(page.locator("html")).toHaveAttribute("lang", "de");
    await expect(page.locator("#preview")).toBeVisible();
    await a11y("gateway-wait-preview", { media: true });

    const ctx = await browser.newContext({ locale: "ko-KR", baseURL: test.info().project.use.baseURL });
    const p = await ctx.newPage();
    for (const [file, vars] of [["blocked.html", {}], ["error.html", {}], ["login.html", { STATE: "signin", MODE: "users", ERROR: "limited" }], ["challenge.html", { MODE: "js", BITS: "30" }]] as const) {
      await p.route(`**/__gw/${file}*`, (r) => r.fulfill({ contentType: "text/html; charset=utf-8", body: render(file, vars) }));
      await p.goto(`/__gw/${file}`);
      await expect(p.locator("html"), `${file}: lang follows the translated text`).toHaveAttribute("lang", "ko");
      expect(await p.title()).toMatch(/[가-힣]/);
      await expect(p.locator("h1")).toHaveText(/[가-힣]/);
    }
    await expect(p.locator("html")).toHaveAttribute("lang", "ko");
    await ctx.close();
  });
});
