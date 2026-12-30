import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { autoCredName, credRows } from "../src/lib/dnsCreds.ts";

const providers = [
  { id: "cloudflare", name: "Cloudflare" },
  { id: "duckdns", name: "DuckDNS" },
];
const credential = (name) => ({ name });

describe("autoCredName", () => {
  it("increments the suffix until the name is free", () => {
    const saved = [credential("Cloudflare"), credential("Cloudflare 2")];
    assert.equal(autoCredName(saved, providers, "cloudflare"), "Cloudflare 3");
  });

  it("uses the provider display name when it has no saved credential", () => {
    assert.equal(autoCredName([], providers, "duckdns"), "DuckDNS");
  });

  it("falls back to the provider id when the provider is not listed", () => {
    assert.equal(autoCredName([], providers, "unknown-dns"), "unknown-dns");
  });
});

describe("credRows", () => {
  it("keeps four rows for a one-line token", () => {
    assert.equal(credRows("dns_duckdns_token=x"), 4);
  });

  it("grows with a multi-line template or pasted key JSON, up to 14 rows", () => {
    assert.equal(credRows("a\nb\nc\nd\ne\nf\ng\nh\ni"), 9);
    assert.equal(credRows("{\n".repeat(40)), 14);
  });
});

describe("DNS credential name limit", () => {
  const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

  it("caps both name inputs at 100 characters to match credentialNameError", () => {
    assert.match(read("../src/components/DnsCredentialsCard.tsx"), /<Input id=\{id\} maxLength=\{100\} value=\{edit\.name\}/);
    assert.match(read("../src/components/DnsFields.tsx"), /<Input id=\{id\} maxLength=\{100\} value=\{value\.name\}/);
    assert.match(read("../../control/internal/api/acme.go"), /DisplayName\(name, 100\)/, "server name limit changed, update the forms");
  });
});
