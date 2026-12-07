import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// The sign-in and account security messages the server sends must have a console translation
// (the FIXED map in ErrorHint.tsx), and that translation must exist in the Korean source.
// The files are read as text: ErrorHint.tsx contains JSX, which node cannot load directly.
const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

const SERVER_MESSAGES = [
  "invalid email or password",
  "too many failed logins, try again later",
  "this account is temporarily locked after repeated failures",
  "current password is incorrect",
  "too many failed attempts, try again later",
  "invalid verification code",
  "the sign-in attempt expired, sign in again",
  "the code does not match; check the device time and try again",
  "password or verification code is incorrect",
  "too many attempts, try again later",
  "invalid setup token (see the corvus container logs)",
  "an administrator already exists",
];

const fixedBlock = /const FIXED: Record<string, Key> = \{([\s\S]*?)\n\};/.exec(read("../src/components/ErrorHint.tsx"))[1];
const fixed = Object.fromEntries([...fixedBlock.matchAll(/"([^"]+)": "(\w+)"/g)].map((m) => [m[1], m[2]]));
const koSource = read("../src/locales/console.i18n.ts");

describe("sign-in error messages", () => {
  it("are mapped to a console key and translated into Korean", () => {
    for (const message of SERVER_MESSAGES) {
      const key = fixed[message];
      assert.ok(key, `no console translation for server message: ${message}`);
      assert.match(koSource, new RegExp(`^\\s*${key}: "[^"]*[\\uAC00-\\uD7A3]`, "m"), `${key} has no Korean text`);
    }
  });
});
