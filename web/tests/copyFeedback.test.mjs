import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// Every copy button must tell the user when the clipboard refuses the copy, otherwise the
// user may think a one-time token or recovery code is on the clipboard when it is not.
const files = [
  "../src/pages/ApiTokens.tsx",
  "../src/pages/Users.tsx",
  "../src/pages/SigninUsers.tsx",
  "../src/pages/Account.tsx",
  "../src/pages/Sso.tsx",
  "../src/pages/Bans.tsx",
  "../src/pages/ProxyHosts.tsx",
  "../src/pages/RedirectionHosts.tsx",
  "../src/pages/Traffic.tsx",
  "../src/components/ui/display.tsx",
];

describe("copy buttons report failure", () => {
  for (const rel of files) {
    it(`shows copyFailed when copyText returns false in ${rel}`, () => {
      const lines = readFileSync(new URL(rel, import.meta.url), "utf8").split("\n");
      lines.forEach((line, i) => {
        if (!/await copyText\(/.test(line)) return;
        const window = lines.slice(i, i + 2).join("\n");
        assert.match(
          window,
          /copyFailed/,
          `copyText call without a copyFailed toast in ${rel}:${i + 1}`,
        );
      });
    });
  }
});
