import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { chBlank, channelBody, channelForm } from "../src/lib/alertChannels.ts";

const form = (kind, over = {}) => ({
  ...chBlank,
  kind,
  ...over,
});

describe("channelForm", () => {
  it("gives a copy of chBlank for a new channel", () => {
    const got = channelForm();
    assert.deepEqual(got, chBlank);
    assert.notEqual(got, chBlank);
  });

  it("copies a saved channel and fills in missing fields", () => {
    const got = channelForm({
      id: 1, name: "ops", kind: "webhook", enabled: false, min_severity: "critical", events: ["rate_limited"],
      has_secret: true,
    });
    assert.equal(got.name, "ops");
    assert.equal(got.kind, "webhook");
    assert.equal(got.enabled, false);
    assert.equal(got.min_severity, "critical");
    assert.deepEqual(got.events, ["rate_limited"]);
    assert.equal(got.has_secret, true);
    assert.deepEqual(got.username, "");
    assert.deepEqual(got.channel, "");
  });

  it("gives empty events for a saved channel with no events", () => {
    const got = channelForm({ id: 2, name: "s", kind: "slack", enabled: true, min_severity: "warning", events: undefined });
    assert.deepEqual(got.events, []);
  });

  it("does not copy a secret, only has_secret", () => {
    const got = channelForm({ id: 1, name: "w", kind: "webhook", enabled: true, min_severity: "info", events: [], has_secret: false });
    assert.equal(got.secret, "");
    assert.equal(got.has_secret, false);
  });
});

describe("channelBody", () => {
  it("sends url for a new Slack channel, even when it is empty", () => {
    const b = channelBody(form("slack", { url: "" }), null);
    assert.ok("url" in b);
    assert.equal(b.url, "");
  });

  it("leaves an empty url out on an edit, and sends a filled url", () => {
    const empty = channelBody(form("slack", { url: "" }), 3);
    assert.ok(!("url" in empty));
    const filled = channelBody(form("slack", { url: "https://hooks.slack.com/x" }), 3);
    assert.equal(filled.url, "https://hooks.slack.com/x");
  });

  it("sends bot_token and chat_id for Telegram and never url", () => {
    const b = channelBody(form("telegram", { bot_token: "tok", chat_id: "cid" }), null);
    assert.equal(b.bot_token, "tok");
    assert.equal(b.chat_id, "cid");
    assert.ok(!("url" in b));
  });

  it("leaves empty bot_token and chat_id out when editing Telegram", () => {
    const b = channelBody(form("telegram", { bot_token: "", chat_id: "cid" }), 4);
    assert.ok(!("bot_token" in b));
    assert.equal(b.chat_id, "cid");
  });

  it("leaves an empty chat_id out when editing Telegram", () => {
    const b = channelBody(form("telegram", { bot_token: "tok", chat_id: "" }), 4);
    assert.ok(!("chat_id" in b));
    assert.equal(b.bot_token, "tok");
  });

  it("always sends username and channel for Mattermost", () => {
    const b = channelBody(form("mattermost", { username: "bot", channel: "alerts" }), null);
    assert.equal(b.username, "bot");
    assert.equal(b.channel, "alerts");
  });

  it("sends empty username and channel for Mattermost, also on an edit", () => {
    for (const id of [null, 6]) {
      const b = channelBody(form("mattermost", { username: "", channel: "" }), id);
      assert.ok("username" in b);
      assert.equal(b.username, "");
      assert.ok("channel" in b);
      assert.equal(b.channel, "");
    }
  });

  it("sends clear_secret: true and no secret for a webhook with clear_secret", () => {
    const b = channelBody(form("webhook", { clear_secret: true, secret: "ignored" }), null);
    assert.equal(b.clear_secret, true);
    assert.ok(!("secret" in b));
  });

  it("sends a filled secret for a new webhook", () => {
    const b = channelBody(form("webhook", { secret: "s3" }), null);
    assert.equal(b.secret, "s3");
  });

  it("sends neither clear_secret nor secret when editing a webhook with an empty secret", () => {
    const b = channelBody(form("webhook", { clear_secret: false, secret: "" }), 5);
    assert.ok(!("clear_secret" in b));
    assert.ok(!("secret" in b));
  });
});
