// End-to-end checks of the admin console against a real corvus-control (console only, no
// gateway): every screen, axe-core accessibility rules, keyboard operation, and statement
// coverage of web/src. See README.md in this directory.
import { defineConfig, devices } from "@playwright/test";
import { fileURLToPath } from "node:url";

const here = fileURLToPath(new URL(".", import.meta.url));
export const PORT = Number(process.env.CORVUS_E2E_PORT ?? 23000);
export const SETUP_TOKEN = "e2e-setup-token-0123456789";
export const STATE = `${here}.tmp/state.json`;

export default defineConfig({
  testDir: "tests",
  outputDir: ".tmp/results",
  fullyParallel: false,
  workers: 1, // one server, one database: the specs run in file order and build on each other's data
  retries: 0,
  forbidOnly: !!process.env.CI,
  timeout: 180_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI ? [["list"], ["github"]] : [["list"]],
  use: {
    baseURL: `http://127.0.0.1:${PORT}`,
    locale: "en-US",
    timezoneId: "UTC",
    reducedMotion: "reduce", // no half-faded elements when axe-core measures contrast
    actionTimeout: 15_000, // a locator that matches nothing fails here, not at the test timeout
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "setup", testMatch: /00-setup\.spec\.ts/, use: { ...devices["Desktop Chrome"] } },
    { name: "console", testIgnore: /00-setup\.spec\.ts/, dependencies: ["setup"], use: { ...devices["Desktop Chrome"], storageState: STATE } },
  ],
  webServer: {
    command: `rm -rf .tmp/data && mkdir -p .tmp/data && exec ${process.env.CORVUS_CONTROL_BIN ?? ".tmp/corvus-control"}`,
    cwd: here,
    url: `http://127.0.0.1:${PORT}/api/status`,
    reuseExistingServer: false,
    timeout: 60_000,
    env: {
      CORVUS_GATEWAY: "0", CORVUS_ADMIN_TLS: "0", CORVUS_ADMIN_LISTEN: `127.0.0.1:${PORT}`,
      CORVUS_DATA_DIR: `${here}.tmp/data`, CORVUS_SETUP_TOKEN: SETUP_TOKEN,
      CORVUS_GEOIP: "off", CORVUS_UPDATE_CHECK: "0",
    },
  },
});
