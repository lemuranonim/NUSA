import { test } from "node:test";
import assert from "node:assert/strict";
import { HostedE2EClient, EMAILS, NAMES, ORIGIN, AUTH, validateAccounts, testPath } from "./hosted-e2e-client.mjs";

const subject = "26c72d65-f0c8-48d3-9079-8ece6c0ec78b";
const config = () => ({ format: 1, project_ref: "hedaedikezigythywwsj", origin: ORIGIN,
  accounts: EMAILS.map((email, i) => ({ email, display_name: NAMES[i], password: "fixture-secret-never-log-1234567890" })) });
function commandClient(fetcher, state, save = async () => {}) {
  const c = new HostedE2EClient({ fetcher, state, save, apply: true });
  c.players = [{ subject, token: "private-fixture-token" }];
  return c;
}

test("a bounded probe's cancellation reaches fetch without retrying or exposing errors", async () => {
  let calls = 0;
  const client = commandClient(async (_url, options) => {
    calls++;
    return new Promise((_resolve, reject) => options.signal.addEventListener("abort", () => reject(new Error("private abort detail")), { once: true }));
  }, {});
  const abort = new AbortController();
  const pending = client.request(testPath("/v1/characters/me"), { signal: abort.signal });
  abort.abort();
  await assert.rejects(pending, /request_failed_no_automatic_mutation_retry/);
  assert.equal(calls, 1);
});
test("primary account, substituted destination and privileged paths are rejected before requests", async () => {
  for (const change of [c => { c.accounts[0].email = "owner@example.com"; }, c => { c.origin = "https://elsewhere.invalid"; }, c => { c.accounts.pop(); }]) {
    const c = config(); change(c); assert.throws(() => validateAccounts(c));
  }
  for (const route of ["https://elsewhere.invalid", "/v1/admin/operations", "/v1/characters/link-local", "/v1/economy/%2e%2e/auth", "/v1/../auth"]) assert.throws(() => testPath(route));
  let called = false;
  const c = commandClient(async () => { called = true; }, { run_id: "unit", commands: {} });
  await assert.rejects(c.request("https://elsewhere.invalid", { headers: { Authorization: "private" } }), /destination_rejected/);
  assert.equal(called, false);
});
test("a lost response after server commit resumes using the same durable idempotency key", async () => {
  let mutations = 0, first = true, snapshot;
  const committed = new Map();
  const fetcher = async (url, options) => {
    assert.equal(url, ORIGIN + "/v1/economy/work");
    const key = options.headers["Idempotency-Key"];
    if (!committed.has(key)) { mutations++; committed.set(key, { id: "work-id", status: "running", wage_minor: 50 }); }
    if (first) { first = false; throw new Error("upstream private connection detail"); }
    return Response.json({ data: committed.get(key) });
  };
  let state = { run_id: "unit", commands: {} };
  let c = commandClient(fetcher, state, async () => { snapshot = JSON.parse(JSON.stringify(state)); });
  await assert.rejects(c.command("work", 0, "/v1/economy/work", { employer_id: "npc" }), /no_automatic_mutation_retry/);
  assert.equal(snapshot.commands.work.status, "intent_saved");
  state = snapshot;
  c = commandClient(fetcher, state, async () => { snapshot = JSON.parse(JSON.stringify(state)); });
  const result = await c.command("work", 0, "/v1/economy/work", { employer_id: "npc" });
  assert.equal(result.id, "work-id");
  assert.equal(mutations, 1);
  await assert.rejects(c.command("work", 0, "/v1/economy/work", { employer_id: "different" }), /checkpoint_payload_changed/);
  assert.equal(mutations, 1);
});
test("checkpoint receipts and bounded errors never include tokens, provider details or response secrets", async () => {
  const state = { run_id: "unit", commands: {} };
  const c = commandClient(async () => Response.json({ data: { id: "recorded", status: "running", access_token: "private-response-token", password: "private-password", email: "private-email" } }), state);
  await c.command("work", 0, "/v1/economy/work", {});
  assert.deepEqual(state.commands.work.receipt, { id: "recorded", status: "running" });
  assert.ok(!JSON.stringify(state).includes("private"));
  const bad = commandClient(async () => Response.json({ error: { code: "password=private-password", message: "private-email" } }, { status: 503 }), { run_id: "bad" });
  await assert.rejects(bad.api(0, "/v1/economy"), e => e.message === "game_command_failed" && !JSON.stringify(e).includes("private"));
});
test("login verifies each identity with Supabase before allowing game operations", async () => {
  let games = 0, verified = 0;
  const c = new HostedE2EClient({ state: { run_id: "unit" }, save: async () => {}, apply: true,
    fetcher: async (url, options) => {
      if (url === AUTH + "/auth/v1/token?grant_type=password") return Response.json({ access_token: "fixture-token" });
      if (url === AUTH + "/auth/v1/user") {
        verified++;
        return Response.json({ id: subject, email: "owner@example.com", email_confirmed_at: "2026-01-01" });
      }
      games++; return Response.json({});
    } });
  await assert.rejects(c.login(config()), /dedicated_test_identity_required/);
  assert.equal(verified, 1); assert.equal(games, 0);
  await assert.rejects(c.api(0, "/v1/economy"), /verified_test_session_required/);
});
test("dry-run client cannot mutate even with a verified fixture session", async () => {
  const c = new HostedE2EClient({ state: { run_id: "unit" }, save: async () => {}, fetcher: () => { throw Error("must not be called"); } });
  c.players = [{ subject, token: "private-fixture-token" }];
  await assert.rejects(c.command("work", 0, "/v1/economy/work", {}), /apply_required/);
  await assert.rejects(c.api(0, "/v1/economy/work", {}, "key"), /apply_required/);
});
