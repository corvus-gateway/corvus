import type { Page } from "@playwright/test";
import { apiCall, dialog, expect, gotoPage, test } from "./fixtures";

async function openDelete(page: Page, name: string) {
  await page.getByRole("button", { name: `Actions for ${name}`, exact: true }).click();
  await page.getByRole("menuitem", { name: "Delete", exact: true }).click();
  return dialog(page);
}

const cases = [
  { pagePath: "/rate-limits", kind: "rate_limit", field: "rate_limit_id", input: { requests_per_second: 10, burst: 20, status_code: 429 } },
  { pagePath: "/waitrooms", kind: "waitroom", field: "waitroom_id", input: { capacity: 100 } },
];

for (const { pagePath, kind, field, input } of cases) {
  const path = `/api${pagePath}`;
  const create = async (page: Page, name: string) => {
    const result = await apiCall<Record<string, { id: number }>>(page.request, "POST", path, { name, ...input });
    return `${path}/${result[kind].id}`;
  };

  test(`${kind}: referenced records name the hosts and cannot be deleted with Enter`, async ({ page }) => {
    const name = "delete-referenced";
    const target = await create(page, name);
    const id = Number(target.split("/").at(-1));
    const domains = Array.from({ length: 6 }, (_, i) => `${kind === "waitroom" ? "queue" : "policy"}-${i + 1}.example.com`);
    for (const domain of domains) {
      await apiCall(page.request, "POST", "/api/proxy-hosts", {
        domains: [domain, `alias.${domain}`], forward_scheme: "http", forward_host: "app", forward_port: 8080, [field]: id,
      });
    }
    const deleteStatuses: number[] = [];
    page.on("response", (r) => {
      if (r.request().method() === "DELETE" && new URL(r.url()).pathname === target) deleteStatuses.push(r.status());
    });

    await gotoPage(page, pagePath);
    const d = await openDelete(page, name);
    await expect.soft(d).toHaveAccessibleDescription(
      `Remove this item from these proxy hosts before deleting it: ${domains.slice(0, 5).join(", ")} +1.`, { timeout: 3_000 },
    );
    const confirm = d.getByRole("button", { name: "Delete", exact: true });
    await expect.soft(confirm).toBeDisabled({ timeout: 1_000 });
    await d.getByRole("button", { name: "Cancel", exact: true }).focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Enter");
    await expect(d).toBeHidden();
    expect(deleteStatuses).toEqual([]);
    await expect(page.getByRole("button", { name, exact: true })).toBeVisible();
  });

  test(`${kind}: unused records still delete`, async ({ page }) => {
    const name = "delete-unused";
    const target = await create(page, name);
    await gotoPage(page, pagePath);
    const d = await openDelete(page, name);
    await expect(d).toHaveAccessibleDescription(/Delete this item\?/);
    const [response] = await Promise.all([
      page.waitForResponse((r) => r.request().method() === "DELETE" && new URL(r.url()).pathname === target),
      d.getByRole("button", { name: "Delete", exact: true }).click(),
    ]);
    expect(response.ok()).toBe(true);
    await expect(page.getByRole("button", { name, exact: true })).toHaveCount(0);
  });

  test(`${kind}: delete stays disabled while checking hosts and on lookup failure`, async ({ page }) => {
    const name = "delete-check-failure";
    await create(page, name);
    const lookup = Promise.withResolvers<void>();
    await page.route("**/api/proxy-hosts", async (route) => {
      await lookup.promise;
      await route.fulfill({ status: 503, json: { message: "Fixture host lookup failed" } });
    });

    await gotoPage(page, pagePath);
    const d = await openDelete(page, name);
    const confirm = d.getByRole("button", { name: "Delete", exact: true });
    try {
      await expect(d).toHaveAccessibleDescription("Checking which proxy hosts use this item…", { timeout: 3_000 });
      await expect(confirm).toBeDisabled();
    } finally {
      lookup.resolve();
    }
    await expect(d).toHaveAccessibleDescription("Could not check which proxy hosts use this item. Close this dialog and try again.");
    await expect(confirm).toBeDisabled();
  });
}
