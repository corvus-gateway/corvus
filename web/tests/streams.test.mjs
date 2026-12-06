import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { protoFields, protoLabel, protoOf } from "../src/lib/streams.ts";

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
