// Redirection hosts, streams, access queues and rate limits: create, edit, switch and delete
// through the forms; each form and each populated list is checked with axe-core.
import { checkDialogKeyboard, dialog, expect, expectToast, gotoPage, openDialog, row, rowAction, saveDialog, snap, test, selectMatching } from "./fixtures";


test("radio groups: one tab stop, arrow keys move and select", async ({ page }) => {
  await gotoPage(page, "/streams");
  const d = await openDialog(page, "Add stream");
  const group = d.getByRole("radiogroup", { name: "Protocol" });
  await group.getByRole("radio", { name: "TCP", exact: true }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(group.getByRole("radio", { name: "UDP", exact: true })).toBeChecked();
  await expect(group.getByRole("radio", { name: "UDP", exact: true })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight"); // wraps
  await expect(group.getByRole("radio", { name: "TCP", exact: true })).toBeChecked();
  await page.keyboard.press("ArrowLeft");
  await expect(group.getByRole("radio", { name: "TCP + UDP" })).toBeChecked();
  // the group is a single tab stop: Tab leaves it
  await page.keyboard.press("Tab");
  expect(await page.evaluate(() => document.activeElement?.getAttribute("role"))).not.toBe("radio");
  await page.keyboard.press("Shift+Tab");
  await expect(group.getByRole("radio", { name: "TCP + UDP" })).toBeFocused();
  await page.keyboard.press("Escape");
  await dialog(page).getByRole("button", { name: "Discard" }).click();
});

test("redirection hosts", async ({ page, a11y }) => {
  await gotoPage(page, "/redirection-hosts", "Redirection hosts");
  await checkDialogKeyboard(page, page.getByRole("main").getByRole("button", { name: "Add redirection" }).first());
  const d = await openDialog(page, "Add redirection");
  await a11y("redirect-dialog");
  await d.getByRole("textbox", { name: "Domains" }).fill("old.example.com");
  await d.getByRole("textbox", { name: "Domains" }).press("Enter");
  await d.getByRole("radio", { name: "https" }).click();
  await d.getByLabel("Target domain").fill("example.com/blog");
  await d.getByLabel("Status code").selectOption({ label: "302 Found (temporary)" });
  await d.getByRole("switch", { name: "Preserve path" }).click();
  await d.getByLabel("Notes").fill("Old marketing domain");
  await saveDialog(page);
  await expectToast(page, /./);
  await expect(row(page, "old.example.com")).toBeVisible();
  await a11y("redirects-list");
  await snap(page, "redirects-list");

  // sort and search
  const th = page.getByRole("columnheader").filter({ has: page.getByRole("button") }).first();
  await th.getByRole("button").click();
  await expect(th).toHaveAttribute("aria-sort", /ascending|descending/);
  await page.getByRole("searchbox").fill("nothing-matches");
  await expect(row(page, "old.example.com")).toHaveCount(0);
  await page.getByRole("searchbox").fill("");

  const sw = row(page, "old.example.com").getByRole("switch");
  await sw.click();
  await expect(sw).not.toBeChecked();
  await sw.click();

  await rowAction(page, "old.example.com", "Edit");
  await dialog(page).getByLabel("Target domain").fill("example.org");
  await saveDialog(page);
  await expect(row(page, "old.example.com")).toContainText("example.org");

  // a second one, then deleted
  await openDialog(page, "Add redirection");
  await dialog(page).getByRole("textbox", { name: "Domains" }).fill("gone.example.com");
  await dialog(page).getByRole("textbox", { name: "Domains" }).press("Enter");
  await dialog(page).getByLabel("Target domain").fill("example.com");
  await saveDialog(page);
  await rowAction(page, "gone.example.com", "Delete");
  await expect(dialog(page)).toHaveAccessibleName(/Delete redirection host/);
  await dialog(page).getByRole("button", { name: "Delete" }).click();
  await expect(row(page, "gone.example.com")).toHaveCount(0);
});

test("streams", async ({ page, a11y }) => {
  await gotoPage(page, "/streams", "Streams");
  const d = await openDialog(page, "Add stream");
  await a11y("stream-dialog");
  // required fields missing: the save button is disabled, not a silent no-op
  await d.getByLabel("Host / IP").fill("db");
  await expect(d.getByRole("button", { name: "Save & deploy" })).toBeDisabled();
  // a port the gateway itself uses: the server's error is shown at the field
  await d.getByLabel("Incoming port").fill("443");
  await d.getByRole("spinbutton", { name: "Port", exact: true }).fill("5432");
  await d.getByRole("button", { name: "Save & deploy" }).click();
  await expect(d.locator('[aria-invalid="true"], [role="alert"]').first()).toBeVisible();
  await snap(page, "stream-error");
  await d.getByLabel("Incoming port").fill("15432");
  await d.getByRole("spinbutton", { name: "Port", exact: true }).fill("5432");
  await d.getByRole("radio", { name: "TCP + UDP" }).click();
  await d.getByRole("switch", { name: "Send PROXY protocol to the backend" }).click();
  await d.getByRole("switch", { name: "Accept PROXY protocol" }).click();
  await snap(page, "stream-pp");
  await a11y("stream-dialog-proxy-protocol", { themes: ["light"] });
  await d.getByRole("switch", { name: "Accept PROXY protocol" }).click();
  await d.getByLabel("Notes").fill("PostgreSQL");
  await saveDialog(page);
  await expect(row(page, "15432")).toBeVisible();
  await a11y("streams-list");

  await openDialog(page, "Add stream");
  await dialog(page).getByLabel("Incoming port").fill("15353");
  await dialog(page).getByLabel("Host / IP").fill("10.0.0.53");
  await dialog(page).getByRole("spinbutton", { name: "Port", exact: true }).fill("53");
  await dialog(page).getByRole("radio", { name: "UDP", exact: true }).click();
  // IP bans apply by default; this stream opts out
  await expect(dialog(page).getByRole("switch", { name: "Apply IP bans" })).toBeChecked();
  await dialog(page).getByRole("switch", { name: "Apply IP bans" }).click();
  await saveDialog(page);
  await expect(row(page, "15353")).toContainText("Bans off");
  await expect(row(page, "15432")).not.toContainText("Bans off");

  await page.getByRole("searchbox").fill("15432");
  await expect(row(page, "15353")).toHaveCount(0);
  await page.getByRole("searchbox").fill("");

  const sw = row(page, "15432").getByRole("switch");
  await sw.click();
  await expect(sw).not.toBeChecked();
  await rowAction(page, "15432", "Edit");
  await dialog(page).getByRole("spinbutton", { name: "Port", exact: true }).fill("5433");
  await saveDialog(page);
  await expect(row(page, "15432")).toContainText("5433");
  await rowAction(page, "15353", "Delete");
  await expect(dialog(page)).toHaveAccessibleName(/Delete stream/);
  await dialog(page).getByRole("button", { name: "Delete" }).click();
  await expect(row(page, "15353")).toHaveCount(0);
});

test("access queues", async ({ page, a11y }) => {
  await gotoPage(page, "/waitrooms", "Access queues");
  const d = await openDialog(page, "Add access queue");
  await a11y("waitroom-dialog");
  await d.getByLabel("Name").fill("Main Sale!"); // invalid characters
  await d.getByRole("button", { name: "Save & deploy" }).click();
  await expect(d.locator('[aria-invalid="true"]').first()).toBeVisible();
  await d.getByLabel("Name").fill("main-sale");
  await d.getByLabel("Max concurrent visitors").fill("250");
  await d.getByLabel("Admission rate").fill("5");
  await d.getByLabel("Inactivity expiry").fill("90");
  await d.getByRole("switch", { name: "Bind admission to the client network" }).click();
  await d.getByRole("radio", { name: "Block access" }).click();
  await expect(d.getByRole("status").last()).toContainText(/fail-closed/);
  await saveDialog(page);
  await expect(page.getByRole("main")).toContainText("main-sale");
  await snap(page, "waitrooms-list");
  await a11y("waitrooms-list");

  // closing a changed form with the Cancel button asks first
  await openDialog(page, "Add access queue");
  await dialog(page).getByLabel("Name").fill("unsaved");
  await dialog(page).getByRole("button", { name: "Cancel" }).click();
  await expect(dialog(page)).toHaveAccessibleName(/Discard changes/);
  await dialog(page).getByRole("button", { name: "Discard" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);

  // the occupancy gauge has a text alternative
  await expect(page.getByRole("main").getByRole("img").first()).toHaveAccessibleName(/.+/);

  // attach it to a proxy host (shows on the dashboard and in the host form)
  await gotoPage(page, "/proxy-hosts");
  await rowAction(page, "app.example.com", "Edit");
  await selectMatching(dialog(page).getByLabel("Access queue"), /main-sale/);
  await snap(page, "proxy-host-waitroom");
  await saveDialog(page);

  await gotoPage(page, "/waitrooms");
  const card = page.getByRole("main");
  await card.getByRole("button", { name: /Actions|Edit/ }).first().click();
  if (await page.getByRole("menu").count()) await page.getByRole("menuitem", { name: "Edit" }).click();
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page).getByLabel("Name")).toBeDisabled();
  await dialog(page).getByLabel("Max concurrent visitors").fill("300");
  await saveDialog(page);
});

test("rate limits", async ({ page, a11y }) => {
  await gotoPage(page, "/rate-limits", "Rate limits");
  const d = await openDialog(page, "Add policy");
  await a11y("rate-limit-dialog");
  await d.getByLabel("Name").fill("api-default");
  await d.getByLabel("Allowed requests").fill("25");
  await d.getByLabel("Per", { exact: true }).selectOption({ label: "Minute" });
  await expect(d.getByText("r/m", { exact: true })).toBeVisible();
  await d.getByLabel("Per", { exact: true }).selectOption({ label: "Second" });
  await d.getByLabel("Burst", { exact: true }).fill("50");
  await d.getByLabel("Burst handling").selectOption({ label: "Slow down to the rate" });
  await d.getByLabel("Served without delay").fill("10");
  await d.getByLabel("Burst handling").selectOption({ label: "Serve at once" });
  await d.getByLabel("Concurrent connections per IP").fill("10");
  await d.getByLabel("Status when limited").selectOption({ label: "503 · Service Unavailable" });
  await d.getByRole("switch", { name: /Observe mode/ }).click();
  await d.getByRole("textbox", { name: "Exempt CIDRs" }).fill("10.0.0.0/8");
  await d.getByRole("textbox", { name: "Exempt CIDRs" }).press("Enter");
  await d.getByRole("textbox", { name: "Exempt CIDRs" }).fill("not-a-cidr");
  await d.getByRole("textbox", { name: "Exempt CIDRs" }).press("Enter");
  await snap(page, "rate-limit-bad-cidr");
  await d.getByRole("button", { name: "Remove not-a-cidr" }).click();
  await saveDialog(page);
  await expect(row(page, "api-default")).toBeVisible();
  await a11y("rate-limits-list");

  // closing a changed form with Escape asks first
  await openDialog(page, "Add policy");
  await dialog(page).getByLabel("Name").fill("unsaved");
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveAccessibleName(/Discard changes/);
  await dialog(page).getByRole("button", { name: "Discard" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await openDialog(page, "Add policy");
  await dialog(page).getByLabel("Name").fill("strict");
  await saveDialog(page);
  await page.getByRole("searchbox").fill("strict");
  await expect(row(page, "api-default")).toHaveCount(0);
  await page.getByRole("searchbox").fill("");

  await rowAction(page, "api-default", "Edit");
  await dialog(page).getByLabel("Burst", { exact: true }).fill("60");
  await saveDialog(page);
  const sw = row(page, "strict").getByRole("switch").first();
  if (await sw.count()) { await sw.click(); await sw.click(); }
  await rowAction(page, "strict", "Delete");
  await expect(dialog(page)).toHaveAccessibleName(/Delete policy/);
  await dialog(page).getByRole("button", { name: "Delete" }).click();
  await expect(row(page, "strict")).toHaveCount(0);

  // attach the policy to a host
  await gotoPage(page, "/proxy-hosts");
  await rowAction(page, "app.example.com", "Edit");
  await selectMatching(dialog(page).getByLabel("Rate limit policy"), /api-default/);
  await saveDialog(page);
  await expect(row(page, "app.example.com")).toBeVisible();
});
