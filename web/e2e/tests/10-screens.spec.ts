// Every screen of the console, as it looks on a fresh install (empty states): it renders,
// has one <h1>, a document title, landmarks, and passes the axe-core WCAG A/AA rules in the
// light and the dark theme.
import { SCREENS, expect, gotoPage, test } from "./fixtures";

for (const path of SCREENS) {
  test(`empty state ${path}`, async ({ page, a11y }) => {
    await gotoPage(page, path);
    await expect(page.locator("h1")).toHaveCount(1);
    await expect(page).toHaveTitle(/.+/);
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("main")).toBeVisible();
    await expect(page.getByRole("navigation").first()).toBeVisible();
    await a11y(`empty${path}`);
  });
}
