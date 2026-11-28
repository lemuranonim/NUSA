import { test } from "node:test";
import assert from "node:assert/strict";
import { checkRecoveryEmail, completePasswordRecovery, requestAccountEmail as guardedAccountEmail, signOutRecoveredSession } from "../apps/web/lib/auth-actions.ts";

const requestAccountEmail = (auth, email, redirect, confirmation = false, check = async () => "registered") => guardedAccountEmail(auth, email, redirect, confirmation, check);

function provider(overrides = {}) {
  const calls = [];
  const auth = {
    async getUser() { calls.push("verify"); return { data: { user: { id: "verified-user" } }, error: null }; },
    async updateUser() { calls.push("update"); return { data: {}, error: null }; },
    async signOut(options) { calls.push(["signout", options.scope]); return { error: null }; },
    async resetPasswordForEmail(email, options) { calls.push(["recovery", email, options.redirectTo]); return { data: {}, error: null }; },
    async resend(options) { calls.push(["confirmation", options]); return { data: {}, error: null }; },
    ...overrides,
  };
  return { auth, calls };
}
test("invalid password inputs never reach credential or session APIs", async () => {
  const { auth, calls } = provider();
  assert.equal((await completePasswordRecovery(auth, "short", "short")).code, "password_short");
  assert.equal((await completePasswordRecovery(auth, "valid-password", "different-password")).code, "password_mismatch");
  assert.deepEqual(calls, []);
});
test("expired or locally fabricated session cannot change a password", async () => {
  const { auth, calls } = provider({ async getUser() { return { data: { user: null }, error: { message: "expired" } }; } });
  assert.equal((await completePasswordRecovery(auth, "valid-password", "valid-password")).code, "session_required");
  assert.deepEqual(calls, []);
});
test("provider verifies identity before updating and revoking refresh sessions", async () => {
  const { auth, calls } = provider();
  assert.deepEqual(await completePasswordRecovery(auth, "valid-password", "valid-password"), { ok: true, code: "password_changed" });
  assert.deepEqual(calls, ["verify", "update", ["signout", "global"]]);
});
test("failed credential update never reports success or signs out", async () => {
  const { auth, calls } = provider({ async updateUser() { return { error: { message: "provider-private-detail" } }; } });
  assert.deepEqual(await completePasswordRecovery(auth, "valid-password", "valid-password"), { ok: false, code: "password_update_failed" });
  assert.deepEqual(calls, ["verify"]);
});
test("signout failure after a successful update is explicit and can be retried without another update", async () => {
  const { auth, calls } = provider({ async signOut() { return { error: new Error("offline") }; } });
  assert.equal((await completePasswordRecovery(auth, "valid-password", "valid-password")).code, "password_changed_signout_failed");
  assert.equal((await signOutRecoveredSession(auth)).code, "password_changed_signout_failed");
  assert.deepEqual(calls, ["verify", "update"]);
});
test("recovery email carries only the entered address and the local callback", async () => {
  const { auth, calls } = provider();
  assert.equal((await requestAccountEmail(auth, " player@example.test ", "http://127.0.0.1:3000/id/account")).code, "email_requested");
  assert.deepEqual(calls, [["recovery", "player@example.test", "http://127.0.0.1:3000/id/account"]]);
});
test("confirmation resend uses signup flow and does not expose provider user data", async () => {
  const { auth, calls } = provider();
  const result = await requestAccountEmail(auth, "player@example.test", "http://127.0.0.1:3000/id/account", true);
  assert.deepEqual(result, { ok: true, code: "email_requested" });
  assert.deepEqual(calls, [["confirmation", { type: "signup", email: "player@example.test", options: { emailRedirectTo: "http://127.0.0.1:3000/id/account" } }]]);
});
test("rate limits and provider failures return bounded non-identifying results", async () => {
  for (const error of [{ status: 429, message: "private-address@example.test" }, { status: 422, message: "account-exists" }]) {
    const { auth } = provider({ async resetPasswordForEmail() { return { error }; } });
    const result = await requestAccountEmail(auth, "player@example.test", "http://localhost/callback");
    assert.equal(result.code, error.status === 429 ? "rate_limited" : "request_failed");
    assert.ok(!JSON.stringify(result).includes(error.message));
  }
  const { auth } = provider({ async resetPasswordForEmail() { throw new Error("network-private-detail"); } });
  assert.deepEqual(await requestAccountEmail(auth, "player@example.test", "http://localhost/callback"), { ok: false, code: "request_failed" });
});

test("unknown and invalid addresses never call the email provider", async () => {
  const { auth, calls } = provider();
  let checked = 0;
  const missing = async () => { checked++; return "email_not_registered"; };
  assert.equal((await requestAccountEmail(auth, "missing@example.test", "https://nusa.example/id/account", false, missing)).code, "email_not_registered");
  assert.equal((await requestAccountEmail(auth, "not an email", "https://nusa.example/id/account", false, missing)).code, "email_invalid");
  assert.deepEqual(calls, []);
  assert.equal(checked, 1);
});

test("eligibility outages and throttling cannot bypass the registration check", async () => {
  for (const code of ["request_failed", "rate_limited"]) {
    const { auth, calls } = provider();
    assert.equal((await requestAccountEmail(auth, "player@example.test", "https://nusa.example/id/account", false, async () => code)).code, code);
    assert.deepEqual(calls, []);
  }
});

test("registration is checked before recovery and normalized consistently", async () => {
  const { auth, calls } = provider();
  const result = await requestAccountEmail(auth, " Player@Example.Test ", "https://nusa.example/id/account", false, async address => {
    assert.equal(address, "player@example.test"); assert.deepEqual(calls, []); return "registered";
  });
  assert.equal(result.code, "email_requested");
  assert.deepEqual(calls, [["recovery", "player@example.test", "https://nusa.example/id/account"]]);
});

test("HTTP eligibility distinguishes a missing account from unavailable or missing endpoints", async () => {
  for (const [status, body, expected] of [
    [200, {data:{registered:true}}, "registered"],
    [404, {error:{code:"ACCOUNT_NOT_REGISTERED"}}, "email_not_registered"],
    [404, {error:{code:"NOT_FOUND"}}, "request_failed"],
    [503, {error:{code:"RECOVERY_CHECK_UNAVAILABLE"}}, "request_failed"],
    [429, {}, "rate_limited"],
    [200, {data:{registered:false}}, "request_failed"],
  ]) {
    const result = await checkRecoveryEmail("player@example.test", async (url, init) => {
      assert.equal(url, "/v1/auth/recovery-check"); assert.equal(init.method, "POST");
      assert.equal(init.cache, "no-store"); assert.equal(JSON.parse(init.body).email, "player@example.test");
      return Response.json(body, {status});
    });
    assert.equal(result, expected);
  }
});
