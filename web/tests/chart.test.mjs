import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { chartSummary, curveSegments, smoothPath } from "../src/lib/chart.ts";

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

describe("smoothPath", () => {
  it("gives an empty path for no points", () => {
    assert.equal(smoothPath([]), "");
  });

  it("gives only the move for a single point", () => {
    assert.equal(smoothPath([[10, 20]]), "M10,20");
  });

  it("gives the move and one curve segment for two points", () => {
    assert.equal(smoothPath([[0, 10], [10, 30]]), "M0,10 C5,10 5,30 10,30");
  });

  it("joins the segments of three points with a space", () => {
    assert.equal(smoothPath([[0, 10], [10, 30], [20, 10]]), "M0,10 C5,10 5,30 10,30 C15,30 15,10 20,10");
  });

  it("writes fractional coordinates as-is", () => {
    assert.equal(smoothPath([[0.5, 1.25], [2.75, 3.5]]), "M0.5,1.25 C1.625,1.25 1.625,3.5 2.75,3.5");
  });
});

describe("curveSegments", () => {
  it("gives an empty string for a single point", () => {
    assert.equal(curveSegments([[3, 4]]), "");
  });

  it("gives the segment without the leading move", () => {
    assert.equal(curveSegments([[0, 10], [10, 30]]), "C5,10 5,30 10,30");
  });

  it("writes fractional coordinates as-is", () => {
    assert.equal(curveSegments([[0, 0], [1.5, 2.25]]), "C0.75,0 0.75,2.25 1.5,2.25");
  });
});
