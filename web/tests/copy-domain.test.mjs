// Regression tests for issue #354: the row-menu "Copy domain" action must only
// report success when the domain actually reached the clipboard.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const ts = require("typescript");
const root = path.resolve(import.meta.dirname, "..");
const read = (p) => readFileSync(path.join(root, p), "utf8");

/** Extract a complete brace-delimited body starting at the first `{` after `start`. */
function blockFrom(src, start) {
  const open = src.indexOf("{", start);
  assert.notEqual(open, -1, "expected a block-bodied arrow function");
  let depth = 0;
  for (let i = open; i < src.length; i++) {
    if (src[i] === "{") depth++;
    else if (src[i] === "}") {
      depth--;
      if (depth === 0) return src.slice(start, i + 1);
    }
  }
  throw new Error("unterminated arrow function body");
}

/** Pull the real onSelect handler out of a page's "Copy domain" menu item. */
function copyDomainHandler(file) {
  const src = read(file);
  const label = src.indexOf('label: t("copyDomain")');
  assert.notEqual(label, -1, `${file}: no Copy domain menu item`);
  const at = src.indexOf("onSelect:", label);
  assert.notEqual(at, -1, `${file}: no onSelect handler`);
  let start = at + "onSelect:".length;
  while (/\s/.test(src[start])) start++;
  return blockFrom(src, start);
}

/** Compile a TS snippet and run it in an isolated scope. */
function evaluate(code, scope) {
  const js = ts.transpileModule(code, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.None },
  }).outputText;
  const names = Object.keys(scope);
  return new Function(...names, `${js}\nreturn typeof handler === "undefined" ? copyText : handler;`)(...names.map((n) => scope[n]));
}

/** The production copyText helper source, taken from the real source. */
function copyTextSource() {
  const src = read("src/lib/utils.ts");
  const at = src.indexOf("export async function copyText");
  assert.notEqual(at, -1, "copyText helper missing");
  return blockFrom(src, at).replace(/^export\s+/, "") + ";";
}

function env({ clipboard = "available", execCommand = true } = {}) {
  const writes = [];
  const elements = [];
  const navigator = clipboard === "missing"
    ? {}
    : {
        clipboard: {
          writeText: async (value) => {
            writes.push(value);
            if (clipboard === "rejected") throw new Error("clipboard permission denied");
          },
        },
      };
  const document = {
    createElement: () => {
      const el = { value: "", style: {}, select() {}, remove() {} };
      elements.push(el);
      return el;
    },
    body: { appendChild() {} },
    execCommand: (cmd) => { assert.equal(cmd, "copy"); return execCommand; },
  };
  const messages = { success: [], error: [] };
  const toast = {
    success: (m) => messages.success.push(m),
    error: (m) => messages.error.push(m),
  };
  return { writes, elements, messages, scope: { navigator, document, toast, t: (k) => k, h: { domains: ["app.example.com"] } } };
}

const pages = ["src/pages/ProxyHosts.tsx", "src/pages/RedirectionHosts.tsx"];

for (const file of pages) {
  const run = async (opts) => {
    const e = env(opts);
    const handler = evaluate(`${copyTextSource()}\nconst handler = ${copyDomainHandler(file)};`, e.scope);
    await handler();
    return e;
  };

  test(`${file}: copies the domain and reports success in a secure context`, async () => {
    const e = await run({ clipboard: "available" });
    assert.deepEqual(e.writes, ["app.example.com"], "domain was not written to the clipboard");
    assert.deepEqual(e.messages.success, ["copied"]);
    assert.deepEqual(e.messages.error, []);
  });

  test(`${file}: does not report success when clipboard is unavailable over HTTP`, async () => {
    const e = await run({ clipboard: "missing", execCommand: false });
    assert.deepEqual(e.messages.success, [], 'shows "Copied" although nothing was copied');
    assert.deepEqual(e.messages.error, ["copyFailed"], "expected an error toast");
  });

  test(`${file}: rejected clipboard write falls back to textarea and reports success`, async () => {
    const e = await run({ clipboard: "rejected", execCommand: true });
    assert.equal(e.elements.length, 1, "textarea fallback was not used");
    assert.equal(e.elements[0].value, "app.example.com");
    assert.deepEqual(e.messages.success, ["copied"]);
    assert.deepEqual(e.messages.error, []);
  });
}
