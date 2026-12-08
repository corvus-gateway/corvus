import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { certificateUsers } from "../src/lib/certificateUsers.ts";

const name = (s) => `${s.incoming_port} ${s.tcp_forwarding ? "TCP" : "UDP"}`;

describe("certificateUsers", () => {
  it("lists proxy hosts, then redirection hosts, then streams that use the certificate", () => {
    const hosts = [{ certificate_id: 7, domains: ["app.example.com", "www.example.com"] }];
    const redirects = [{ certificate_id: 7, domains: ["old.example.com"] }];
    const streams = [{ certificate_id: 7, incoming_port: 8443, tcp_forwarding: true }];
    assert.deepEqual(certificateUsers(7, hosts, redirects, streams, name), [
      "app.example.com", "old.example.com", "8443 TCP",
    ]);
  });

  it("leaves out records with no certificate or another certificate", () => {
    const hosts = [
      { certificate_id: null, domains: ["plain.example.com"] },
      { certificate_id: 8, domains: ["other.example.com"] },
    ];
    const redirects = [
      { certificate_id: null, domains: ["r1.example.com"] },
      { certificate_id: 8, domains: ["r2.example.com"] },
    ];
    const streams = [
      { certificate_id: null, incoming_port: 2222, tcp_forwarding: true },
      { certificate_id: 8, incoming_port: 5353, tcp_forwarding: false },
    ];
    assert.deepEqual(certificateUsers(7, hosts, redirects, streams, name), []);
  });

  it("returns an empty list when there are no records", () => {
    assert.deepEqual(certificateUsers(7, [], [], [], name), []);
  });
});
