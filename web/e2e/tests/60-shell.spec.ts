// The frame around every page: skip link, navigation, user menu, languages, themes, the
// narrow-screen drawer, reflow and zoom; then the pages outside the frame: sign-in (password,
// two-step verification, SSO error), the read-only role, a failed page and a server that is down.
import { createHmac } from "node:crypto";
import type { Page } from "@playwright/test";
import { ADMIN, SCREENS, apiCall, checkDialogKeyboard, dialog, expect, expectToast, focused, gotoPage, snap, tabOrder, test } from "./fixtures";

/** RFC 6238 code for a base32 secret (what an authenticator app shows). */
function totp(secret: string, at = Date.now()) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secret.replace(/=+$/, "").toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const mac = createHmac("sha1", key).update(counter).digest();
  const o = mac[mac.length - 1] & 15;
  return String((mac.readUInt32BE(o) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

async function typeCode(page: Page, scope: ReturnType<Page["getByRole"]>, code: string) {
  await scope.getByRole("group", { name: "Verification code" }).getByRole("textbox").first().focus();
  await page.keyboard.type(code);
}

// Routes whose content is still wider than a 320px viewport (docs/assurance/accessibility.md,
// "Known limitations"). Remove a route from this list when it is fixed; every other route is enforced.
const REFLOW_OPEN = ["/", "/rate-limits", "/security-rules", "/certificates", "/audit", "/users", "/settings/retention"];

test.describe("frame", () => {
  test("skip link is the first tab stop and moves focus to the content", async ({ page }) => {
    await gotoPage(page, "/proxy-hosts");
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", { name: "Skip to content" });
    await expect(skip).toBeFocused();
    await expect(skip).toBeInViewport(); // visible once focused
    await page.keyboard.press("Enter");
    await expect(page.locator("main#main")).toBeFocused();
    // the next Tab lands inside the page content, not back in the header
    await page.keyboard.press("Tab");
    expect(await page.evaluate(() => !!document.activeElement?.closest("main"))).toBe(true);
  });

  test("everything in the header and navigation is reachable in order, with a visible focus indicator", async ({ page }) => {
    await gotoPage(page, "/");
    const stops = await tabOrder(page, 34);
    const names = stops.map((s) => s.name);
    expect(names[0]).toBe("Skip to content");
    for (const n of ["Collapse sidebar", "Dashboard", "Proxy hosts", "Certificates", "Users"]) expect(names.join(" | "), `tab order contains ${n}`).toContain(n);
    expect(names.indexOf("Dashboard")).toBeLessThan(names.indexOf("Proxy hosts"));
    expect(names.findIndex((n) => n.startsWith("User menu"))).toBeLessThan(names.indexOf("Dashboard")); // header before sidebar, as on screen
    for (const s of stops) expect(s.visibleIndicator, `focus indicator on <${s.tag}> ${s.name}`).toBe(true);
    // current page is exposed to assistive technology
    await expect(page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Dashboard" })).toHaveAttribute("aria-current", "page");
  });

  test("user menu: keyboard, languages (html lang follows), themes", async ({ page, a11y }) => {
    await gotoPage(page, "/proxy-hosts");
    const trigger = page.getByRole("button", { name: /^User menu/ });
    await expect(trigger).toHaveAccessibleName(/Ada Admin/); // the visible name is part of the accessible name
    await trigger.focus();
    await page.keyboard.press("Enter");
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();
    await a11y("user-menu");
    await snap(page, "user-menu");
    await page.keyboard.press("Escape");
    await expect(trigger).toBeFocused();

    // every language: the page language is announced correctly and the screen still passes
    const names: Record<string, string> = { ko: "한국어", zh: "简体中文", ja: "日本語", ru: "Русский", fr: "Français", de: "Deutsch", es: "Español", nl: "Nederlands", en: "English" };
    for (const [code, label] of Object.entries(names)) {
      await page.getByRole("banner").getByRole("button").last().click();
      await page.getByRole("menuitemradio", { name: label }).click();
      await expect(page.locator("html")).toHaveAttribute("lang", code);
      await expect(page.getByRole("menuitemradio", { name: label })).toHaveAttribute("aria-checked", "true");
      await page.keyboard.press("Escape");
      await expect(page.locator("main h1")).toBeVisible();
      if (code !== "en") await a11y(`proxy-hosts-${code}`, { themes: ["light"] });
    }
    // a form in another language (labels come from the same keys)
    await page.getByRole("banner").getByRole("button").last().click();
    await page.getByRole("menuitemradio", { name: "한국어" }).click();
    await page.keyboard.press("Escape");
    await page.goto("/streams");
    await page.getByRole("main").getByRole("button").filter({ hasText: /추가/ }).first().click();
    await expect(dialog(page)).toBeVisible();
    await a11y("stream-dialog-ko");
    await page.keyboard.press("Escape");
    await page.getByRole("banner").getByRole("button").last().click();
    await page.getByRole("menuitemradio", { name: "English" }).click();
    await page.keyboard.press("Escape");

    // themes
    await trigger.click();
    await page.getByRole("menuitemradio", { name: "Dark" }).click();
    await expect(page.locator("html")).toHaveClass(/dark/);
    await page.getByRole("menuitemradio", { name: "Light" }).click();
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    await page.getByRole("menuitemradio", { name: "System" }).click();
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(page.locator("html")).toHaveClass(/dark/);
    await page.emulateMedia({ colorScheme: "light" });
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    // the account page is reached from the menu with the keyboard
    await page.keyboard.press("Escape");
    await trigger.focus();
    await page.keyboard.press("Enter");
    await page.getByRole("menuitem", { name: "Account security" }).press("Enter");
    await expect(page.locator("main h1")).toHaveText("Account security");
  });

  test("collapsed sidebar keeps link names; tooltips appear on keyboard focus", async ({ page, a11y }) => {
    await gotoPage(page, "/");
    await page.getByRole("banner").getByRole("button", { name: "Collapse sidebar" }).click();
    const nav = page.getByRole("navigation", { name: "Main navigation" });
    await expect(nav.getByRole("link", { name: "Proxy hosts" })).toBeVisible(); // icon only, still named
    // Reach the link with the Tab key: Radix tooltips do not open on focus that follows a
    // pointer interaction (the click above), only on keyboard focus.
    await nav.getByRole("link", { name: "Dashboard" }).focus();
    await page.keyboard.press("Tab");
    await expect(nav.getByRole("link", { name: "Proxy hosts" })).toBeFocused();
    await expect(page.getByRole("tooltip")).toContainText("Proxy hosts");
    await a11y("sidebar-collapsed");
    await page.keyboard.press("Enter");
    await expect(page.locator("main h1")).toHaveText("Proxy hosts");
    await page.reload();
    await expect(page.getByRole("banner").getByRole("button", { name: "Expand sidebar" })).toBeVisible(); // remembered
    await page.getByRole("complementary").getByRole("button", { name: "Expand sidebar" }).click();
    await expect(page.getByRole("banner").getByRole("button", { name: "Collapse sidebar" })).toBeVisible();
  });

  test("narrow screen: navigation drawer traps focus and returns it; pages reflow at 320px", async ({ page, a11y }) => {
    await page.setViewportSize({ width: 375, height: 740 });
    await gotoPage(page, "/proxy-hosts");
    const menuButton = page.getByRole("button", { name: "Menu", exact: true });
    await checkDialogKeyboard(page, menuButton, { tabs: 30 });
    await menuButton.click();
    await a11y("mobile-drawer");
    await dialog(page).getByRole("link", { name: "Streams" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.locator("main h1")).toHaveText("Streams");
    await a11y("streams-mobile", { themes: ["light"] });

    // WCAG 1.4.10 Reflow: 320 CSS px (= 1280px at 400% zoom). No page needs two-dimensional
    // scrolling; data tables scroll inside their own container.
    await page.setViewportSize({ width: 320, height: 640 });
    for (const path of SCREENS) {
      await gotoPage(page, path);
      const o = await page.evaluate(() => {
        const main = document.querySelector("main")!;
        return { doc: document.documentElement.scrollWidth - document.documentElement.clientWidth, main: main.scrollWidth - main.clientWidth, header: document.querySelector("header")!.scrollWidth - document.querySelector("header")!.clientWidth };
      });
      expect.soft(o.doc, `the document does not scroll sideways at 320px: ${path}`).toBe(0);
      if (REFLOW_OPEN.includes(path)) test.info().annotations.push({ type: "known issue", description: `320px: content of ${path} is wider than the viewport by ${o.main}px` });
      else expect.soft(o.main, `no horizontal scrolling at 320px: ${path}`).toBe(0);
    }
    // a form at 320px
    await gotoPage(page, "/proxy-hosts");
    await page.getByRole("main").getByRole("button", { name: "Add proxy host" }).first().click();
    await expect(dialog(page)).toBeVisible();
    const w = await dialog(page).evaluate((d) => ({ over: d.scrollWidth - d.clientWidth, right: d.getBoundingClientRect().right, vw: innerWidth }));
    expect(w.over, "the form does not scroll sideways at 320px").toBeLessThanOrEqual(1);
    expect(w.right).toBeLessThanOrEqual(w.vw + 1);
    await a11y("proxy-host-dialog-320", { themes: ["light"] });
  });

  test("text spacing and 200% text size do not hide content", async ({ page }) => {
    // WCAG 1.4.12: the spacing a user style sheet may set
    await gotoPage(page, "/proxy-hosts");
    await page.addStyleTag({ content: "* { line-height: 1.5 !important; letter-spacing: 0.12em !important; word-spacing: 0.16em !important; } p { margin-bottom: 2em !important; }" });
    const clipped = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>("main button, main th, main td, main label, main h1, main p, nav a")].filter((e) => {
      const cs = getComputedStyle(e);
      if (cs.textOverflow === "ellipsis" || e.closest(".truncate")) return false; // deliberate truncation keeps a title / full text elsewhere
      return cs.overflow !== "visible" && (e.scrollHeight > e.clientHeight + 2) && cs.overflowY === "hidden";
    }).map((e) => e.textContent!.trim().slice(0, 40)));
    expect(clipped, "text clipped with WCAG 1.4.12 spacing").toEqual([]);
    // WCAG 1.4.4: 200% (a 1280px window zoomed to 200% is a 640px viewport)
    await page.setViewportSize({ width: 640, height: 360 });
    for (const path of ["/", "/proxy-hosts", "/traffic", "/security-rules", "/account"]) {
      await gotoPage(page, path);
      const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth + (document.querySelector("main")!.scrollWidth - document.querySelector("main")!.clientWidth));
      expect.soft(over, `no horizontal scrolling at 200% zoom: ${path}`).toBe(0);
      await expect(page.locator("main h1")).toBeInViewport();
    }
  });

  test("a page that cannot be loaded says so and leaves the navigation usable", async ({ page, a11y }) => {
    await gotoPage(page, "/");
    await page.route("**/assets/Streams-*.js", (r) => r.abort());
    await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Streams" }).click();
    const alert = page.getByRole("main").getByRole("alert");
    await expect(alert).toBeVisible();
    await expect(alert.getByRole("heading", { level: 1 })).toHaveText("This page could not be shown");
    await a11y("page-failed");
    await page.unroute("**/assets/Streams-*.js");
    await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Dashboard" }).click();
    await expect(page.locator("main h1")).toHaveText("Dashboard");
  });

  test("a new page starts at the top; anchors and query changes keep their position", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 500 });
    await gotoPage(page, "/", "Dashboard");
    const main = page.locator("main#main");
    await main.evaluate((el) => { el.scrollTop = el.scrollHeight; });
    await expect.poll(() => main.evaluate((el) => el.scrollTop)).toBeGreaterThan(100);
    await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Certificates" }).click();
    await expect(page.locator("main h1")).toHaveText("Certificates");
    await expect.poll(() => main.evaluate((el) => el.scrollTop)).toBe(0);

    await main.evaluate((el) => { el.scrollTop = el.scrollHeight; });
    const kept = await main.evaluate((el) => el.scrollTop);
    expect(kept).toBeGreaterThan(0);
    await page.evaluate(() => history.pushState(history.state, "", "/certificates?q=example"));
    await expect.poll(() => main.evaluate((el) => el.scrollTop)).toBe(kept);

    await gotoPage(page, "/network#proxy-protocol", "Network");
    await expect(page).toHaveURL(/\/network#proxy-protocol$/);
    const target = page.locator("#proxy-protocol");
    await expect(target).toBeVisible();
    await expect.poll(() => Promise.all([
      main.evaluate((el) => el.scrollTop),
      target.evaluate((el) => el.getBoundingClientRect().top),
    ]).then(([scrolled, top]) => scrolled > 0 && top < 700)).toBe(true);
  });

  test("server unreachable: announced, retry works", async ({ page, a11y }) => {
    await page.route("**/api/status", (r) => r.abort());
    await page.goto("/");
    const alert = page.getByRole("alert");
    await expect(alert.getByRole("heading", { level: 1 })).toHaveText("Cannot reach the server");
    await a11y("server-down");
    await page.unroute("**/api/status");
    await alert.getByRole("button", { name: "Retry now" }).press("Enter");
    await expect(page.locator("main h1")).toHaveText("Dashboard");
    // the session ending while the console is open leads to the sign-in form
    await page.route("**/api/**", (r) => r.fulfill({ status: 401, json: { error: "unauthorized" } }));
    await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Proxy hosts" }).click();
    await expect(page.getByLabel("Email")).toBeVisible();
  });
});

test.describe("signed out", () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test("sign-in page: labels, wrong password, show password, options, SSO error", async ({ page, a11y }) => {
    await page.goto("/");
    await expect(page.getByLabel("Email")).toBeFocused();
    await expect(page.locator("h1")).toHaveCount(1);
    await a11y("login");
    await expect(page.getByLabel("Email")).toHaveAttribute("autocomplete", "username");
    await expect(page.getByLabel("Password", { exact: true })).toHaveAttribute("autocomplete", "current-password");
    const order = (await tabOrder(page, 4)).map((s) => s.name);
    expect(order.slice(0, 3)).toEqual(["password", "Show password", "Other options"]);

    await page.getByLabel("Email").fill(ADMIN.email);
    await page.getByLabel("Password", { exact: true }).fill("not the password");
    await page.keyboard.press("Enter");
    await expect(page.getByRole("alert")).toBeVisible();
    await expect(page.getByRole("alert")).not.toBeEmpty();
    await a11y("login-error");
    await snap(page, "login-error");

    const eye = page.getByRole("button", { name: "Show password" });
    await eye.focus();
    await page.keyboard.press("Space");
    await expect(page.getByRole("button", { name: "Hide password" })).toHaveAttribute("aria-pressed", "true");
    await expect(page.locator("#password")).toHaveAttribute("type", "text");
    await page.keyboard.press("Space");

    const other = page.getByRole("button", { name: "Other options" });
    await expect(other).toHaveAttribute("aria-expanded", "false");
    await other.press("Enter");
    await expect(other).toHaveAttribute("aria-expanded", "true");
    await page.getByLabel("Language").selectOption("ko");
    await expect(page.locator("html")).toHaveAttribute("lang", "ko");
    await a11y("login-ko", { themes: ["light"] });
    await page.locator("#ck-lang").selectOption("en");
    await page.getByLabel("Theme").selectOption("dark");
    await expect(page.locator("html")).toHaveClass(/dark/);
    await a11y("login-options", { themes: ["dark"] });
    await page.getByLabel("Theme").selectOption("system");

    // a failed SSO sign-in comes back with ?sso_error=
    await page.goto("/?sso_error=domain");
    await expect(page.getByRole("alert")).toContainText("Sign-in is not allowed for this email domain.");
    await a11y("login-sso-error", { themes: ["light"] });
    expect(new URL(page.url()).search).toBe("");
    // with SSO configured a second way in is offered
    await page.route("**/api/auth/sso", (r) => r.fulfill({ json: { enabled: true, display_name: "Example ID" } }));
    await page.goto("/?sso_error=nonsense");
    await expect(page.getByRole("link", { name: "Example ID" })).toBeVisible();
    await a11y("login-sso-button", { themes: ["light"] });
    // 320px
    await page.setViewportSize({ width: 320, height: 640 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(1);
  });

  test("two-step verification: set up, sign in with a code and with a recovery code, turn off", async ({ page, a11y }) => {
    await page.goto("/");
    await page.getByLabel("Email").fill(ADMIN.email);
    await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
    await page.keyboard.press("Enter");
    await expect(page.locator("main h1")).toBeVisible();
    await gotoPage(page, "/account", "Account security");

    const enable = page.getByRole("button", { name: "Set up two-step verification" });
    await enable.focus();
    await page.keyboard.press("Enter");
    const d = dialog(page);
    await expect(d).toBeVisible();
    await expect(d.getByRole("img")).toHaveAccessibleName(/QR/);
    await a11y("mfa-setup");
    await snap(page, "mfa-setup");
    const secret = (await d.locator("code").first().innerText()).trim();
    // a wrong code first: error announced, the boxes are cleared for another try
    await typeCode(page, d, "000000");
    await expect(d.getByRole("alert")).toBeVisible();
    const boxes = d.getByRole("group", { name: "Verification code" }).getByRole("textbox");
    for (const box of await boxes.all()) await expect(box).toHaveValue("");
    await expect(boxes.first(), "focus is back on the first box for the next try").toBeFocused();
    await typeCode(page, d, totp(secret));
    await expect(d).toHaveAccessibleName("Save your recovery codes");
    await a11y("mfa-recovery-codes");
    const codes = await d.locator("code").allInnerTexts();
    expect(codes.length).toBeGreaterThan(4);
    await d.getByRole("button", { name: "Copy all" }).click();
    const dl = page.waitForEvent("download");
    await d.getByRole("button", { name: "Download" }).click();
    await (await dl).cancel();
    await d.getByRole("button", { name: "I've saved them" }).click();
    await expect(page.getByRole("button", { name: "Turn off two-step verification" })).toBeVisible();

    // sign out from the menu, sign in with the second step
    await page.getByRole("button", { name: /^User menu/ }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await page.getByLabel("Email").fill(ADMIN.email);
    await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
    await page.keyboard.press("Enter");
    await expect(page.getByRole("heading", { name: "Two-step verification" })).toBeVisible();
    await expect(page.getByRole("group", { name: "Verification code" }).getByRole("textbox").first()).toBeFocused();
    await a11y("login-mfa");
    await snap(page, "login-mfa");
    await typeCode(page, page.getByRole("main").or(page.locator("body")).first(), "000000");
    await expect(page.getByRole("alert")).toBeVisible();
    await page.getByRole("button", { name: "Use a recovery code" }).click();
    await expect(page.getByLabel("Recovery code")).toBeFocused();
    await a11y("login-mfa-recovery", { themes: ["light"] });
    await page.getByRole("button", { name: "Use authenticator code" }).click();
    await page.getByRole("button", { name: "Back" }).click();
    await expect(page.getByLabel("Email")).toBeVisible();
    await page.getByLabel("Email").fill(ADMIN.email);
    await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Use a recovery code" }).click();
    await page.getByLabel("Recovery code").fill(codes[0].trim());
    await page.keyboard.press("Enter");
    await expect(page.locator("main h1")).toBeVisible();

    // turn it off again (password + current code)
    await gotoPage(page, "/account");
    const off = page.getByRole("button", { name: "Turn off two-step verification" });
    await checkDialogKeyboard(page, off, { tabs: 8 });
    await off.click();
    await a11y("mfa-disable-dialog", { themes: ["light"] });
    await dialog(page).getByLabel("Password").fill(ADMIN.password);
    await dialog(page).getByLabel("Authenticator or recovery code").fill(codes[1].trim()); // a code is accepted once: the current one was used above
    await dialog(page).getByRole("button", { name: "Turn off two-step verification" }).click();
    await expectToast(page, /./);
    await expect(page.getByRole("button", { name: "Set up two-step verification" })).toBeVisible();
  });

  test("viewer role: the console is read-only and says so in its structure", async ({ page, a11y }) => {
    // the viewer account was made by the administrator in 40-system.spec.ts
    await page.goto("/");
    await page.getByLabel("Email").fill("vera@example.com");
    await page.getByLabel("Password", { exact: true }).fill("viewer password 12345");
    await page.keyboard.press("Enter");
    await expect(page.locator("main h1")).toBeVisible();
    // admin-only navigation is not offered
    const nav = page.getByRole("navigation", { name: "Main navigation" });
    await expect(nav.getByRole("link", { name: "Users", exact: true })).toHaveCount(0);
    await expect(nav.getByRole("link", { name: "Proxy hosts" })).toBeVisible();
    for (const path of ["/proxy-hosts", "/redirection-hosts", "/streams", "/waitrooms", "/rate-limits", "/security-rules", "/ip-lists", "/signin-users", "/bans", "/certificates", "/network", "/settings/pages", "/alerts", "/deployments", "/settings/retention", "/traffic", "/account"]) {
      await gotoPage(page, path);
      await expect(page.getByRole("main").getByRole("button", { name: /^Add |^Ban IP$|^Deploy now$/ }), `no create buttons for a viewer: ${path}`).toHaveCount(0);
    }
    await gotoPage(page, "/proxy-hosts");
    await a11y("viewer-proxy-hosts");
    // rows open read-only: the fields are disabled, there is no save button
    const first = page.getByRole("main").getByRole("row").nth(1);
    await expect(first.getByRole("switch")).toBeDisabled();
    await snap(page, "viewer-proxy-hosts");
    const view = first.getByRole("button", { name: /View|Actions/ });
    if (await view.count()) {
      await view.first().click();
      if (await page.getByRole("menu").count()) await page.getByRole("menuitem").first().click();
      if (await page.getByRole("dialog").count()) {
        await expect(dialog(page).getByRole("button", { name: "Save & deploy" })).toHaveCount(0);
        await a11y("viewer-proxy-host-dialog", { themes: ["light"] });
        await page.keyboard.press("Escape");
      }
    }
    await gotoPage(page, "/security-rules");
    await a11y("viewer-security-rules", { themes: ["light"] });
    await gotoPage(page, "/settings/pages");
    await a11y("viewer-custom-pages", { themes: ["light"] });
    expect((await focused(page)).tag).toBeTruthy();
    await page.getByRole("button", { name: /^User menu/ }).click();
    await expect(page.getByRole("menu")).toContainText("Viewer");
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await expect(page.getByLabel("Email")).toBeVisible();
  });
});
