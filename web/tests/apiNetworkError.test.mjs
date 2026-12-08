import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import * as api from "../src/api.ts";

// When the browser cannot reach the server, fetch() rejects with a TypeError. The console must
// turn that into a NetworkError (not an ApiError, so App.tsx still shows the "Cannot reach the
// server" screen rather than a sign-in form) so the translated message is shown instead of the
// browser's own English text.
const original = globalThis.fetch;
afterEach(() => { globalThis.fetch = original; });

const unreachable = () => { globalThis.fetch = async () => { throw new TypeError("Failed to fetch"); }; };
const rejection = (p) => p.then(() => assert.fail("expected a rejection"), (e) => e);

describe("network failures", () => {
  it("api.get rejects with NetworkError", async () => {
    unreachable();
    const err = await rejection(api.api.get("/api/status"));
    assert.equal(err.name, "NetworkError");
    assert.ok(!(err instanceof api.ApiError));
  });

  it("getText rejects with NetworkError", async () => {
    unreachable();
    const err = await rejection(api.getText("/api/export"));
    assert.equal(err.name, "NetworkError");
    assert.ok(!(err instanceof api.ApiError));
  });

  // BackupCard's uploadBackup() calls send() with a FormData body; it lives in a .tsx file with JSX,
  // so the test exercises send() with the same kind of call.
  it("send with a FormData upload rejects with NetworkError", async () => {
    unreachable();
    const fd = new FormData();
    fd.append("file", new Blob(["x"]), "backup.tar");
    const err = await rejection(api.send("/api/backup/restore", { method: "POST", body: fd }));
    assert.equal(err.name, "NetworkError");
    assert.ok(!(err instanceof api.ApiError));
  });

  it("send passes a caller's abort through unchanged", async () => {
    const abort = new DOMException("aborted", "AbortError");
    globalThis.fetch = async () => { throw abort; };
    const err = await rejection(api.send("/api/status"));
    assert.equal(err, abort);
    assert.equal(err.name, "AbortError");
  });
});
