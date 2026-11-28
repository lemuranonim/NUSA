import { test } from "node:test";
import assert from "node:assert/strict";
import { createInvocationProvider, proxyBackend } from "../apps/web/lib/backend-proxy.ts";

const hosted = {
  VERCEL: "1", NUSA_BACKEND_AUTH_MODE: "google-oidc", NUSA_WORLD_API_URL: "https://nusa-api-test.run.app",
  NUSA_GCP_WIF_AUDIENCE: "//iam.googleapis.com/projects/299028666737/locations/global/workloadIdentityPools/nusa-vercel/providers/nusa",
  NUSA_GCP_INVOKER_SERVICE_ACCOUNT: "nusa-vercel-invoker@nusa-staging-hedaedike.iam.gserviceaccount.com",
};
function fixture(options = {}) {
  const calls = [];
  return { calls, deps: {
    async oidcToken() { return "vercel-fixture-token"; },
    async fetch(url, init) {
      calls.push({ url, init });
      if (String(url).includes("sts.googleapis.com")) return Response.json({ access_token: "google-access-fixture", token_type: "Bearer" });
      if (String(url).includes("iamcredentials.googleapis.com")) return Response.json({ token: "google-identity-fixture" });
      return Response.json({ ok: true }, { headers: { "X-Request-ID": "backend-request", "Set-Cookie": "local-session=fixture", "X-Serverless-Authorization": "must-never-escape" } });
    }, ...options,
  } };
}

test("hosted requests fail closed without a fixed Cloud Run origin or WIF configuration", async () => {
  for (const env of [
    { VERCEL: "1" }, { ...hosted, NUSA_BACKEND_AUTH_MODE: "local" },
    { ...hosted, NUSA_WORLD_API_URL: "http://127.0.0.1:8081" },
    { ...hosted, NUSA_WORLD_API_URL: "https://unrelated.example" },
    { ...hosted, NUSA_WORLD_API_URL: "https://user:secret@nusa-api-test.run.app" },
    { ...hosted, NUSA_WORLD_API_URL: "https://nusa-api-test.run.app/v1" },
    { ...hosted, NUSA_GCP_WIF_AUDIENCE: "https://attacker.example" },
  ]) {
    const { calls, deps } = fixture();
    const result = await proxyBackend(new Request("https://nusa.example/v1/auth/config"), env, deps);
    assert.equal(result.status, 503);
    assert.equal(calls.length, 0);
  }
});
test("IAM identity is generated for the configured service and stays separate from the player's JWT", async () => {
  const { calls, deps } = fixture();
  const result = await proxyBackend(new Request("https://nusa.example/v1/characters/me?view=compact", {
    headers: { Authorization: "Bearer player-fixture", Cookie: "unrelated=private", Origin: "https://nusa.example", "X-Serverless-Authorization": "Bearer attacker", "X-Forwarded-For": "forged", "X-Vercel-Oidc-Token": "forged", "Idempotency-Key": "fixture-command" },
  }), hosted, deps);
  assert.equal(result.status, 200);
  const form = calls[0].init.body;
  assert.equal(form.get("subject_token"), "vercel-fixture-token");
  assert.equal(form.get("audience"), hosted.NUSA_GCP_WIF_AUDIENCE);
  assert.equal(calls[1].init.headers.Authorization, "Bearer google-access-fixture");
  assert.equal(JSON.parse(calls[1].init.body).audience, hosted.NUSA_WORLD_API_URL);
  assert.equal(calls[2].url, "https://nusa-api-test.run.app/v1/characters/me?view=compact");
  const outgoing = calls[2].init.headers;
  assert.equal(outgoing.get("authorization"), "Bearer player-fixture");
  assert.equal(outgoing.get("x-serverless-authorization"), "Bearer google-identity-fixture");
  assert.equal(outgoing.get("origin"), "https://nusa.example");
  assert.equal(outgoing.get("idempotency-key"), "fixture-command");
  for (const key of ["cookie", "x-forwarded-for", "x-vercel-oidc-token"]) assert.equal(outgoing.get(key), null);
  assert.equal(result.headers.get("set-cookie"), null);
  assert.equal(result.headers.get("x-serverless-authorization"), null);
  assert.equal(result.headers.get("cache-control"), "private, no-store");
  assert.equal(result.headers.get("x-request-id"), "backend-request");
});
test("exchange failure exposes no provider detail and never calls the game backend", async () => {
  let calls = 0;
  const { deps } = fixture({ async fetch() { calls++; return Response.json({ error: "private-provider-detail-token" }, { status: 403 }); } });
  const result = await proxyBackend(new Request("https://nusa.example/v1/characters/me"), hosted, deps);
  assert.equal(result.status, 503);
  assert.equal(calls, 1);
  assert.doesNotMatch(await result.text(), /private-provider|token/);
});
test("missing workload token does not fall back to unauthenticated invocation", async () => {
  const { calls, deps } = fixture({ async oidcToken() { throw new Error("missing"); } });
  assert.equal((await proxyBackend(new Request("https://nusa.example/v1/auth/config"), hosted, deps)).status, 503);
  assert.equal(calls.length, 0);
});
test("redirects are never followed with player or invocation credentials", async () => {
  const { calls, deps } = fixture();
  const original = deps.fetch;
  deps.fetch = async (url, init) => String(url).endsWith("/v1/auth/config") ? new Response(null, { status: 307, headers: { location: "https://attacker.example" } }) : original(url, init);
  const result = await proxyBackend(new Request("https://nusa.example/v1/auth/config"), hosted, deps);
  assert.equal(result.status, 502);
  assert.equal(result.headers.get("location"), null);
  assert.equal(calls.length, 2);
});
test("local development keeps cookie/CSRF and command bodies working without any cloud token", async () => {
  const { calls, deps } = fixture({ async oidcToken() { throw new Error("must not be called"); } });
  const result = await proxyBackend(new Request("http://127.0.0.1:3000/v1/commands/work", {
    method: "POST", body: '{"job":"farm"}', headers: { Cookie: "nusa=fixture", "X-CSRF-Token": "fixture-csrf", "Content-Type": "application/json" },
  }), {}, deps);
  assert.equal(result.status, 200);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "http://127.0.0.1:8081/v1/commands/work");
  assert.equal(calls[0].init.headers.get("cookie"), "nusa=fixture");
  assert.equal(calls[0].init.headers.get("x-csrf-token"), "fixture-csrf");
  assert.equal(new TextDecoder().decode(calls[0].init.body), '{"job":"farm"}');
  assert.equal(result.headers.get("set-cookie"), "local-session=fixture");
});
test("the bridge rejects non-API and encoded separator paths before any credential exchange", async () => {
  for (const path of ["/metrics", "/api/me", "/v1/%2F%2Fattacker.example", "/v1/thing%5cprivate"]) {
    const { calls, deps } = fixture();
    assert.equal((await proxyBackend(new Request(`https://nusa.example${path}`), hosted, deps)).status, 400);
    assert.equal(calls.length, 0);
  }
});
test("oversized commands are stopped before exchanging or forwarding credentials", async () => {
  const { calls, deps } = fixture();
  const response = await proxyBackend(new Request("https://nusa.example/v1/commands/work", { method: "POST", body: "x".repeat(16_385) }), hosted, deps);
  assert.equal(response.status, 413);
  assert.equal(calls.length, 0);
});

const jwt = (exp, extra = {}) => `fixture.${Buffer.from(JSON.stringify({ exp, ...extra })).toString("base64url")}.fixture`;
function cachedFixture(options = {}) {
  let clock = 1_800_000_000_000, workload = jwt(clock / 1000 + 3600), status = 200;
  const { calls, deps } = fixture({
    async oidcToken() { return workload; },
    async fetch(url, init) {
      calls.push({ url, init });
      if (String(url).includes("sts.googleapis.com")) return Response.json({ access_token: "access-fixture", token_type: "Bearer" });
      if (String(url).includes("iamcredentials.googleapis.com")) return Response.json({ token: jwt(clock / 1000 + 3600) });
      return Response.json({ actor: init.headers.get("authorization") }, { status });
    },
    ...options,
  });
  deps.invocation = createInvocationProvider(deps, () => clock);
  return { calls, deps, advance: ms => { clock += ms; }, workload: token => { workload = token; }, status: code => { status = code; } };
}
const request = (player = "first", method = "GET") => new Request("https://nusa.example/v1/characters/me", {
  method, headers: { Authorization: `Bearer ${player}` }, ...(method === "POST" ? { body: "{}" } : {}),
});

test("workload credentials are reused while player identity, responses and privacy remain per request", async () => {
  const { calls, deps } = cachedFixture();
  const first = await proxyBackend(request("first"), hosted, deps), second = await proxyBackend(request("second"), hosted, deps);
  assert.equal(first.headers.get("x-nusa-invocation-cache"), "miss");
  assert.equal(second.headers.get("x-nusa-invocation-cache"), "hit");
  assert.equal(calls.length, 4); // One STS + one IAM + two independent game reads.
  assert.deepEqual(await first.json(), { actor: "Bearer first" });
  assert.deepEqual(await second.json(), { actor: "Bearer second" });
  assert.equal(second.headers.get("cache-control"), "private, no-store");
  assert.match(second.headers.get("server-timing"), /^invocation;dur=\d+\.\d, upstream;dur=\d+\.\d, proxy;dur=\d+\.\d$/);
  assert.doesNotMatch([...second.headers].join(), /fixture\.|Bearer|googleapis|serviceAccounts/);
});

test("concurrent reads share the exchange without sharing private backend reads", async () => {
  const { calls, deps } = cachedFixture();
  const results = await Promise.all(Array.from({ length: 12 }, (_, i) => proxyBackend(request(String(i)), hosted, deps)));
  assert.equal(calls.filter(c => c.url.includes("sts.googleapis.com")).length, 1);
  assert.equal(calls.filter(c => c.url.includes("iamcredentials.googleapis.com")).length, 1);
  for (const [i, result] of results.entries()) assert.deepEqual(await result.json(), { actor: `Bearer ${i}` });
});

test("two-minute maximum reuse and workload expiry margin force a fresh exchange", async () => {
  const { calls, deps, advance, workload } = cachedFixture();
  await proxyBackend(request(), hosted, deps);
  advance(120_001);
  await proxyBackend(request(), hosted, deps);
  assert.equal(calls.filter(c => c.url.includes("sts.googleapis.com")).length, 2);
  workload(jwt(1_800_000_000 + 120 + 70));
  await proxyBackend(request(), hosted, deps);
  advance(10_000);
  const result = await proxyBackend(request(), hosted, deps);
  assert.notEqual(result.headers.get("x-nusa-invocation-cache"), "hit");
});

test("changing origin, service account, provider or workload token cannot reuse an older grant", async () => {
  const { calls, deps, workload } = cachedFixture();
  await proxyBackend(request(), hosted, deps);
  for (const env of [
    { ...hosted, NUSA_WORLD_API_URL: "https://nusa-other.run.app" },
    { ...hosted, NUSA_GCP_INVOKER_SERVICE_ACCOUNT: "other@nusa-staging-hedaedike.iam.gserviceaccount.com" },
    { ...hosted, NUSA_GCP_WIF_AUDIENCE: hosted.NUSA_GCP_WIF_AUDIENCE + "-other" },
  ]) assert.equal((await proxyBackend(request(), env, deps)).headers.get("x-nusa-invocation-cache"), "miss");
  workload(jwt(1_800_003_600, { sub: "different-workload" }));
  assert.equal((await proxyBackend(request(), hosted, deps)).headers.get("x-nusa-invocation-cache"), "miss");
  assert.equal(calls.filter(c => c.url.includes("sts.googleapis.com")).length, 5);
  workload("");
  assert.equal((await proxyBackend(request(), hosted, deps)).status, 503);
  assert.equal(calls.filter(c => c.url.includes("sts.googleapis.com")).length, 5);
});

test("denied commands evict cached credentials and are never replayed automatically", async () => {
  const { calls, deps, status } = cachedFixture();
  await proxyBackend(request(), hosted, deps);
  status(403);
  assert.equal((await proxyBackend(request("first", "POST"), hosted, deps)).status, 403);
  assert.equal(calls.filter(c => c.init.method === "POST" && !c.url.includes("googleapis.com")).length, 1);
  status(200);
  assert.equal((await proxyBackend(request(), hosted, deps)).headers.get("x-nusa-invocation-cache"), "miss");
});

test("failed exchanges are not cached or exposed and a later request can recover", async () => {
  let fails = true;
  const f = cachedFixture();
  const original = f.deps.fetch;
  f.deps.fetch = async (url, init) => fails && String(url).includes("sts.googleapis.com") ? Response.json({ private: "must-not-escape" }, { status: 503 }) : original(url, init);
  const failed = await proxyBackend(request(), hosted, f.deps);
  assert.equal(failed.status, 503);
  assert.doesNotMatch(await failed.text(), /must-not-escape/);
  fails = false;
  assert.equal((await proxyBackend(request(), hosted, f.deps)).status, 200);
});

test("one cancelled caller does not cancel another caller sharing the same exchange", async () => {
  let release;
  const barrier = new Promise(resolve => { release = resolve; });
  const f = cachedFixture();
  const original = f.deps.fetch;
  f.deps.fetch = async (url, init) => { if (String(url).includes("sts.googleapis.com")) await barrier; return original(url, init); };
  const abort = new AbortController();
  const cancelled = proxyBackend(new Request(request(), { signal: abort.signal }), hosted, f.deps);
  const live = proxyBackend(request("live"), hosted, f.deps);
  abort.abort(); release();
  assert.equal((await cancelled).status, 503);
  assert.deepEqual(await (await live).json(), { actor: "Bearer live" });
});

test("opaque or near-expiry credentials remain uncached", async () => {
  const f = cachedFixture();
  f.workload("opaque-workload");
  assert.equal((await proxyBackend(request(), hosted, f.deps)).headers.get("x-nusa-invocation-cache"), "uncached");
  assert.equal((await proxyBackend(request(), hosted, f.deps)).headers.get("x-nusa-invocation-cache"), "uncached");
  assert.equal(f.calls.filter(c => c.url.includes("sts.googleapis.com")).length, 2);
});
