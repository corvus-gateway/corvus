import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { scrapeConfig } from "../src/lib/scrapeConfig.ts";

describe("scrapeConfig", () => {
  it("renders a valid space-indented Prometheus scrape_configs block", () => {
    const token = "crv_test_token_123";
    const host = "corvus.example.com:9443";
    const text = scrapeConfig(token, host);
    const lines = text.split("\n");

    assert.equal(lines[0], "scrape_configs:");
    assert.ok(!text.endsWith("\n"));
    assert.ok(!text.includes("\t"));

    const tokenLines = lines.filter((line) => line.includes(token));
    assert.deepEqual(tokenLines, [`      credentials: ${token}`]);

    const targetLines = lines.filter((line) => line.trimStart().startsWith("- targets:"));
    assert.deepEqual(targetLines, [`      - targets: ["${host}"]`]);
    assert.equal(text.split(host).length - 1, 1);

    assert.ok(lines.includes("    scheme: https"));
    assert.ok(lines.includes("    metrics_path: /metrics"));
    assert.ok(lines.includes("      type: Bearer"));
  });
});
