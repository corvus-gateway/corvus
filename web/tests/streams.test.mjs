import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { protoFields, protoLabel, protoOf, streamCertBadge } from "../src/lib/streams.ts";

const stream = (tcp_forwarding, udp_forwarding) => ({ tcp_forwarding, udp_forwarding });

describe("protoOf", () => {
  it("gives tcp, udp and both for the flag combinations", () => {
    assert.equal(protoOf(stream(true, false)), "tcp");
    assert.equal(protoOf(stream(false, true)), "udp");
    assert.equal(protoOf(stream(true, true)), "both");
  });

  it("treats a stream with neither flag set as tcp", () => {
    assert.equal(protoOf(stream(false, false)), "tcp");
  });
});

describe("protoLabel", () => {
  it("labels TCP only, UDP only and both", () => {
    assert.equal(protoLabel(stream(true, false)), "TCP");
    assert.equal(protoLabel(stream(false, true)), "UDP");
    assert.equal(protoLabel(stream(true, true)), "TCP + UDP");
  });

  it("gives an empty label when neither flag is set", () => {
    assert.equal(protoLabel(stream(false, false)), "");
  });
});

describe("protoFields", () => {
  it("turns TCP off for udp and clears the certificate and PROXY protocol settings", () => {
    assert.deepEqual(protoFields("udp"), {
      tcp_forwarding: false,
      udp_forwarding: true,
      certificate_id: null,
      proxy_protocol_in: false,
      proxy_protocol_out: false,
    });
  });

  it("sets the two flags for tcp and both without touching the TLS or PROXY protocol fields", () => {
    assert.deepEqual(protoFields("tcp"), { tcp_forwarding: true, udp_forwarding: false });
    assert.deepEqual(protoFields("both"), { tcp_forwarding: true, udp_forwarding: true });
  });
});

describe("streamCertBadge", () => {
  it("returns null when no certificate is attached", () => {
    assert.equal(streamCertBadge(undefined, "Error"), null);
  });

  it("uses ok for valid certificates and info for pending ones", () => {
    assert.deepEqual(streamCertBadge({ name: "db.example.com", status: "valid" }, "Error"), {
      tone: "ok",
      text: "db.example.com",
    });
    assert.deepEqual(streamCertBadge({ name: "db.example.com" }, "Error"), {
      tone: "ok",
      text: "db.example.com",
    });
    assert.deepEqual(streamCertBadge({ name: "db.example.com", status: "pending" }, "Error"), {
      tone: "info",
      text: "db.example.com",
    });
  });

  it("uses danger with last_error in the tooltip and aria-label when issuance failed", () => {
    assert.deepEqual(
      streamCertBadge({ name: "db.example.com", status: "error", last_error: "DNS timeout" }, "Error"),
      {
        tone: "danger",
        text: "db.example.com · Error",
        tip: "DNS timeout",
        ariaLabel: "db.example.com · Error: DNS timeout",
      },
    );
  });

  it("falls back to the error label when last_error is empty", () => {
    assert.deepEqual(
      streamCertBadge({ name: "db.example.com", status: "error", last_error: "" }, "Error"),
      {
        tone: "danger",
        text: "db.example.com · Error",
        tip: "Error",
        ariaLabel: "db.example.com · Error: Error",
      },
    );
  });
});
