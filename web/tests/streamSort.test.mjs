import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortStreams } from "../src/lib/streamSort.ts";

const stream = (id, incoming, host, port) => ({ id, incoming_port: incoming, forward_host: host, forward_port: port });

const ssh = stream(1, 443, "db.lan", 5432);
const web = stream(2, 80, "web.lan", 8080);
const pg = stream(3, 5432, "db.lan", 22);
const mqtt = stream(4, 1883, "Broker.lan", 1883);

const all = [ssh, web, pg, mqtt];
const sorted = (key, dir = 1) => [...all].sort((a, b) => sortStreams(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("sortStreams", () => {
  it("sorts the incoming port as a number, not as text", () => {
    assert.deepEqual(ids(sorted("incoming")), [2, 1, 4, 3]);
    assert.deepEqual(ids(sorted("incoming", -1)), [3, 4, 1, 2]);
  });

  it("sorts by forward host, then by forward port", () => {
    assert.deepEqual(ids(sorted("forward")), [4, 3, 1, 2]);
    assert.deepEqual(ids(sorted("forward", -1)), [2, 1, 3, 4]);
  });

  it("compares the forward port as a number", () => {
    const rows = [stream(1, 1, "a", 5432), stream(2, 2, "a", 80)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortStreams(a, b, { key: "forward", dir: 1 }))), [2, 1]);
  });

  it("keeps the original order of equal rows", () => {
    const rows = [stream(1, 80, "a", 1), stream(2, 80, "b", 1)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortStreams(a, b, { key: "incoming", dir: -1 }))), [1, 2]);
  });
});
