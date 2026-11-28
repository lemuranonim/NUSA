import { test } from "node:test";
import assert from "node:assert/strict";
import { subscribePrivateInvalidations } from "../apps/web/lib/realtime-client.ts";

const config = { configured: true, url: "https://provider.example.test", publishable_key: "public", local_onboarding: true, realtime_enabled: true };
function fixture(overrides = {}) {
  const calls = [], channels = [];
  const client = {
    auth: { async getSession() { calls.push("session"); return { data: { session: { access_token: "fixture-token", user: { id: "fixture-user" } } } }; } },
    realtime: { async setAuth() { calls.push("authorize"); } },
    channel(topic, options) {
      calls.push(["channel", topic, options.config.private]);
      const channel = { on(_kind, _filter, receive) { this.receive = receive; return this; }, subscribe() { return this; } };
      channels.push(channel); return channel;
    },
    async removeChannel(channel) { calls.push(["remove", channels.indexOf(channel)]); },
    ...overrides,
  };
  return { client, calls, channels };
}
test("Auth configuration alone never opens a Realtime connection", async () => {
  for (const disabled of [{ ...config, realtime_enabled: false }, { ...config, realtime_enabled: undefined }, { ...config, configured: false }]) {
    const f = fixture();
    const dispose = await subscribePrivateInvalidations(disabled, f.client, "world", () => {}, () => false);
    dispose(); assert.deepEqual(f.calls, []);
  }
});
test("enabled Realtime uses private topics, filters world/malformed payloads, deduplicates and removes subscriptions", async () => {
  const f = fixture(); let changes = 0;
  const dispose = await subscribePrivateInvalidations(config, f.client, "world", () => changes++, () => false);
  assert.deepEqual(f.calls, ["session", "authorize", ["channel", "world:world", true], ["channel", "user:fixture-user", true]]);
  f.channels[0].receive({ payload: { event_id: "event", world_id: "world" } });
  f.channels[1].receive({ payload: { event_id: "event", world_id: "world" } });
  f.channels[0].receive({ payload: { event_id: "other", world_id: "another-world" } });
  f.channels[0].receive({ payload: { event_id: {}, world_id: "world" } });
  f.channels[0].receive({}); assert.equal(changes, 1);
  dispose(); assert.deepEqual(f.calls.slice(-2), [["remove", 0], ["remove", 1]]);
});
test("no session and a cancelled effect never create subscriptions", async () => {
  const f = fixture({ auth: { async getSession() { return { data: { session: null } }; } } });
  await subscribePrivateInvalidations(config, f.client, "world", () => {}, () => false);
  assert.deepEqual(f.calls, []);
  const other = fixture(); await subscribePrivateInvalidations(config, other.client, "world", () => {}, () => true);
  assert.deepEqual(other.calls, []);
});
test("cancellation during authentication prevents late channel creation", async () => {
  let cancelled = false;
  const f = fixture({ realtime: { async setAuth() { cancelled = true; } } });
  await subscribePrivateInvalidations(config, f.client, "world", () => {}, () => cancelled);
  assert.deepEqual(f.calls, ["session"]);
});
