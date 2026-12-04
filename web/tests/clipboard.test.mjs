import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { copyText } from "../src/lib/clipboard.ts";

// A document that records what the copy fallback does to it: listeners, the copy command,
// and anything that would move focus or change the selection.
function fakeDocument({ execResult = true, clipboardData = true } = {}) {
  const listeners = new Set();
  const doc = {
    touched: [],
    data: {},
    addEventListener: (type, fn) => { if (type === "copy") listeners.add(fn); },
    removeEventListener: (type, fn) => { if (type === "copy") listeners.delete(fn); },
    get listeners() { return listeners.size; },
    execCommand(cmd) {
      assert.equal(cmd, "copy");
      const e = {
        clipboardData: clipboardData ? { setData: (k, v) => { doc.data[k] = v; } } : null,
        preventDefault() { e.prevented = true; },
      };
      for (const fn of listeners) fn(e);
      doc.prevented = !!e.prevented;
      return execResult;
    },
    createElement: () => { doc.touched.push("createElement"); return {}; },
    get body() { doc.touched.push("body"); return {}; },
    get activeElement() { doc.touched.push("activeElement"); return null; },
  };
  return doc;
}

function setClipboard(writeText) {
  Object.defineProperty(globalThis, "navigator", { value: writeText ? { clipboard: { writeText } } : {}, configurable: true });
}

afterEach(() => { delete globalThis.document; });

describe("copyText", () => {
  it("uses the Clipboard API when it works", async () => {
    let got;
    setClipboard(async (s) => { got = s; });
    globalThis.document = fakeDocument();
    assert.equal(await copyText("app.example.com"), true);
    assert.equal(got, "app.example.com");
  });

  it("falls back to the copy event when the Clipboard API refuses, without touching focus or selection", async () => {
    setClipboard(async () => { throw new Error("NotAllowedError"); });
    const doc = (globalThis.document = fakeDocument());
    assert.equal(await copyText("app.example.com"), true);
    assert.deepEqual(doc.data, { "text/plain": "app.example.com" });
    assert.equal(doc.prevented, true);
    assert.deepEqual(doc.touched, []);
    assert.equal(doc.listeners, 0, "the copy listener is removed again");
  });

  it("falls back when there is no Clipboard API (plain HTTP)", async () => {
    setClipboard(null);
    const doc = (globalThis.document = fakeDocument());
    assert.equal(await copyText("x"), true);
    assert.deepEqual(doc.data, { "text/plain": "x" });
  });

  it("reports failure when the copy command is refused or wrote nothing", async () => {
    setClipboard(null);
    globalThis.document = fakeDocument({ execResult: false });
    assert.equal(await copyText("x"), false);
    globalThis.document = fakeDocument({ clipboardData: false });
    assert.equal(await copyText("x"), false);
    globalThis.document = { ...fakeDocument(), execCommand: () => { throw new Error("no"); } };
    assert.equal(await copyText("x"), false);
  });
});
