// First start: the setup page creates the first administrator. Runs before everything else
// and saves the signed-in session for the other specs.
import { STATE, SETUP_TOKEN } from "../playwright.config";
import { ADMIN, expect, focused, test } from "./fixtures";

test("setup page: labels, errors, keyboard-only completion", async ({ page, a11y }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 2 })).toBeVisible();
  await a11y("setup", { themes: ["light"] }); // the sign-in card is always light

  // every input has a label a screen reader announces
  for (const name of ["Setup token", "Email", "Name", "Password"]) await expect(page.getByLabel(name, { exact: true })).toBeVisible();

  // a wrong token: the error is tied to the field and announced
  await page.getByLabel("Setup token").fill("wrong-token");
  await page.getByLabel("Email").fill(ADMIN.email);
  await page.getByLabel("Name").fill(ADMIN.name);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.keyboard.press("Enter");
  const alert = page.getByRole("alert").first();
  await expect(alert).toBeVisible();
  await a11y("setup-error", { themes: ["light"] });

  // keyboard only: Tab reaches every field in visual order, then the button
  await page.getByLabel("Setup token").focus();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type(SETUP_TOKEN);
  const order: string[] = [];
  for (let i = 0; i < 4; i++) { await page.keyboard.press("Tab"); const f = await focused(page); order.push(f.tag); expect(f.visibleIndicator, `focus indicator on stop ${i}`).toBe(true); }
  expect(order).toEqual(["input", "input", "input", "button"]);
  await page.keyboard.press("Enter");

  await expect(page.locator("main h1")).toBeVisible();
  await page.context().storageState({ path: STATE });
});
