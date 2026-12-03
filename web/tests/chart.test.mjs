import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { chartSummary } from "../src/lib/chart.ts";

const series = [{ key: "ok", label: "2xx" }, { key: "err", label: "5xx" }];

describe("chartSummary", () => {
  it("gives the latest and the highest value of each series", () => {
    const points = [{ v: { ok: 10, err: 4 } }, { v: { ok: 30, err: 1 } }, { v: { ok: 20, err: 2 } }];
    assert.deepEqual(chartSummary(points, series), [{ label: "2xx", last: 20, max: 30 }, { label: "5xx", last: 2, max: 4 }]);
  });

  it("counts a value missing from a point as zero", () => {
    assert.deepEqual(chartSummary([{ v: { ok: 5 } }, { v: {} }], series), [{ label: "2xx", last: 0, max: 5 }, { label: "5xx", last: 0, max: 0 }]);
  });

  it("returns zeros for a chart without points", () => {
    assert.deepEqual(chartSummary([], series), [{ label: "2xx", last: 0, max: 0 }, { label: "5xx", last: 0, max: 0 }]);
  });

  it("returns nothing when there are no series", () => {
    assert.deepEqual(chartSummary([{ v: { ok: 1 } }], []), []);
  });
});
