import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/RateLimits.tsx", import.meta.url), "utf8");
const validate = readFileSync(new URL("../../control/internal/validate/validate.go", import.meta.url), "utf8").replace(/(\d)_(?=\d)/g, "$1");

// Same ranges as validate.RateLimit on the server.
const limits = {
  burst: [0, 100_000],
  max_connections: [0, 100_000],
};

describe("RateLimits form limits", () => {
  for (const [field, [lo, hi]] of Object.entries(limits)) {
    it(`${field} accepts ${lo} to ${hi}`, () => {
      const input = new RegExp(`<NumberInput id=\\{id\\} min=\\{${lo}\\} max=\\{${hi}\\} value=\\{f\\.${field}\\b`);
      assert.match(page, input);
      const server = new RegExp(`r\\.\\w+ < ${lo} \\|\\| r\\.\\w+ > ${hi} \\{\\n\\s*errs\\.add\\("${field}", "range"`);
      assert.match(validate, server, "server range changed, update the form");
    });
  }

  it("limits the rate to 1-100000 per second and 1-6000000 per minute", () => {
    assert.match(page, /<NumberInput id=\{id\} min=\{1\} max=\{perMinute \? 6000000 : 100000\} value=\{rate\}/);
    assert.match(validate, /const MaxRequestsPerMinute = 6000000\n/, "server range changed, update the form");
    assert.match(validate, /r\.RequestsPerSecond < 1 \|\| r\.RequestsPerSecond > 100000:/, "server range changed, update the form");
  });

  it("caps the name at 64 characters", () => {
    assert.match(page, /<Input id=\{id\} maxLength=\{64\} value=\{f\.name\}/);
    assert.match(validate, /policyNameRe = regexp\.MustCompile\(`\^\[A-Za-z0-9\]\[A-Za-z0-9 _\.-\]\{0,63\}\$`\)/, "server range changed, update the form");
  });
});
