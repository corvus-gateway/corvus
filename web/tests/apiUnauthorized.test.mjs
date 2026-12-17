import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, it } from "node:test";
import { ApiError, api, apiError, getText, postForm } from "../src/api.ts";

// A 401 means the session expired (or was signed out in another tab). Every request of the
// console must then send corvus:unauthorized, which App.tsx answers with the sign-in form. The
// backup upload used its own fetch and only showed "HTTP 401" under the upload button.
const realFetch = globalThis.fetch;
let events;
beforeEach(() => {
  events = 0;
  globalThis.window = new EventTarget();
  globalThis.window.addEventListener("corvus:unauthorized", () => { events++; });
});
afterEach(() => { globalThis.fetch = realFetch; delete globalThis.window; });

const answer = (status, body) => {
  globalThis.fetch = () => Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));
};
const apiErr = (status, message) => (e) => {
  assert.ok(e instanceof ApiError, `expected an ApiError, got ${e?.constructor?.name}`);
  assert.equal(e.status, status);
  if (message) assert.equal(e.message, message);
  return true;
};

describe("apiError", () => {
  it("sends corvus:unauthorized on a 401", () => {
    const e = apiError(401, { message: "unauthorized" }, "/api/backup/restore");
    assert.ok(e instanceof ApiError);
    assert.equal(e.status, 401);
    assert.equal(e.message, "unauthorized");
    assert.equal(events, 1);
  });

  it("does not for a wrong password at sign-in", () => {
    apiError(401, { message: "invalid credentials" }, "/api/auth/login");
    apiError(401, null, "/api/auth/login/mfa");
    assert.equal(events, 0);
  });

  it("does not for other statuses", () => {
    for (const s of [400, 403, 404, 413, 422, 500, 502]) assert.equal(apiError(s, null, "/api/hosts").status, s);
    assert.equal(events, 0);
  });
});

describe("expired session", () => {
  it("backup upload (postForm) goes to the sign-in page", async () => {
    answer(401, { error: "unauthorized", message: "unauthorized" });
    await assert.rejects(postForm("/api/backup/restore", new FormData()), apiErr(401));
    assert.equal(events, 1);
  });

  it("api.get and getText go to the sign-in page", async () => {
    answer(401, { error: "unauthorized", message: "unauthorized" });
    await assert.rejects(api.get("/api/hosts"), apiErr(401));
    await assert.rejects(getText("/api/audit/export"), apiErr(401));
    assert.equal(events, 2);
  });
});

describe("backup upload, other answers", () => {
  it("keeps the server message for a rejected file", async () => {
    answer(400, { error: "bad_request", message: "invalid backup: not a gzip file" });
    await assert.rejects(postForm("/api/backup/restore", new FormData()), apiErr(400, "invalid backup: not a gzip file"));
    assert.equal(events, 0);
  });

  it("an answer that is not JSON (a proxy's 413 page) still gives the status", async () => {
    globalThis.fetch = () => Promise.resolve(new Response("<html>Request Entity Too Large</html>", { status: 413 }));
    await assert.rejects(postForm("/api/backup/restore", new FormData()), apiErr(413, "HTTP 413"));
    assert.equal(events, 0);
  });

  it("returns the parsed status and sends the CSRF header", async () => {
    let init;
    globalThis.fetch = (_url, i) => { init = i; return Promise.resolve(new Response(JSON.stringify({ state: "uploaded" }), { status: 200 })); };
    assert.deepEqual(await postForm("/api/backup/restore", new FormData()), { state: "uploaded" });
    assert.equal(init.method, "POST");
    assert.equal(init.headers["X-Corvus-Request"], "1");
    assert.ok(init.body instanceof FormData);
  });
});

describe("no request bypasses the API client", () => {
  it("BackupCard uploads through postForm", () => {
    const src = readFileSync(new URL("../src/components/BackupCard.tsx", import.meta.url), "utf8");
    assert.match(src, /postForm<RestoreStatus>\("\/api\/backup\/restore"/);
    assert.doesNotMatch(src, /\b(?:apiFetch|fetch)\(/);
  });
});
