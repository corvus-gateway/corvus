import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, describe, it } from "node:test";
import { ApiError, NetworkError, api, apiFetch, getText, postForm } from "../src/api.ts";

// #781: when the server does not answer at all, fetch rejects with the browser's own TypeError
// ("Failed to fetch", "Load failed", ...). The API client must turn that into a NetworkError, so
// the console can say the Corvus server could not be reached in the console language. It must not
// be an ApiError: App.tsx shows the sign-in form for an ApiError below 500.
const realFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = realFetch; });

const unreachable = () => { globalThis.fetch = () => Promise.reject(new TypeError("Failed to fetch")); };
const isNetworkError = (e) => {
  assert.ok(e instanceof NetworkError, `expected a NetworkError, got ${e?.constructor?.name}: ${e?.message}`);
  assert.ok(!(e instanceof ApiError), "a NetworkError must not be an ApiError");
  assert.ok(e.cause instanceof TypeError);
  return true;
};

describe("server that does not answer", () => {
  it("api.get rejects with a NetworkError", async () => {
    unreachable();
    await assert.rejects(api.get("/api/status"), isNetworkError);
  });

  it("api.post rejects with a NetworkError", async () => {
    unreachable();
    await assert.rejects(api.post("/api/auth/login", { username: "a", password: "b" }), isNetworkError);
  });

  it("getText rejects with a NetworkError", async () => {
    unreachable();
    await assert.rejects(getText("/api/audit/export"), isNetworkError);
  });

  it("postForm (backup upload) rejects with a NetworkError", async () => {
    unreachable();
    await assert.rejects(postForm("/api/backup/restore", new FormData()), isNetworkError);
  });

  it("a cancelled request is passed on as an AbortError, not a NetworkError", async () => {
    globalThis.fetch = () => Promise.reject(new DOMException("The operation was aborted.", "AbortError"));
    await assert.rejects(apiFetch("/api/status"), (e) => e instanceof DOMException && e.name === "AbortError" && !(e instanceof NetworkError));
  });

  it("an HTTP error is still an ApiError with its message", async () => {
    globalThis.fetch = async () => new Response(JSON.stringify({ error: "internal", message: "boom" }), { status: 500 });
    await assert.rejects(api.get("/api/status"), (e) => e instanceof ApiError && !(e instanceof NetworkError) && e.status === 500 && e.message === "boom");
  });
});

// The rest has JSX or needs React, which node cannot load directly: the files are read as text.
const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

describe("console text for a NetworkError", () => {
  it("the backup upload goes through postForm (apiFetch)", () => {
    const src = read("../src/components/BackupCard.tsx");
    assert.match(src, /postForm<RestoreStatus>\("\/api\/backup\/restore"/);
    assert.doesNotMatch(src, /(?<![\w.])fetch\(/);
  });

  it("the connection check shows the translated sentence", () => {
    assert.match(read("../src/components/ConnCheck.tsx"), /e instanceof NetworkError \? t\("serverUnreachable"\)/);
  });

  it("errorText and useSubmit show the translated sentence", () => {
    assert.match(read("../src/components/ErrorHint.tsx"), /if \(e instanceof NetworkError\) return t\("serverUnreachable"\);/);
    assert.match(read("../src/components/common.tsx"), /e instanceof ApiError \|\| e instanceof NetworkError \? e : new Error/);
  });

  it("the sentence exists in Korean and English", () => {
    assert.match(read("../src/locales/ko.ts"), /^\s*serverUnreachable: "Corvus [^"]*[가-힣]/m);
    assert.match(read("../src/locales/en.ts"), /^\s*serverUnreachable: "The Corvus server did not answer\./m);
  });
});
