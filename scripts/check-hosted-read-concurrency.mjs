import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { root } from "./go.mjs";
import { HostedE2EClient, E2EError, ORIGIN, testPath } from "./hosted-e2e-client.mjs";

// Six concurrent readers, three existing approved identities, 84 GET maximum.
// No new users, assets, game commands, admin grants, or mutation retries.
const result = { checked_at: new Date().toISOString(), target: ORIGIN, scenario: "bounded_concurrent_reads",
  identities: 3, concurrent_readers: 6, planned_reads: 84, game_commands: 0, checks: [], passed: false };
let client;
try {
  const state = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/checkpoint.json"), "utf8"));
  const config = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/accounts.json"), "utf8"));
  if (state.origin !== ORIGIN || state.actors?.length !== 3) throw new E2EError("active_test_world_required");
  client = new HostedE2EClient({ state, save: async () => {}, apply: false });
  await client.login(config);
  const deadline = AbortSignal.timeout(120000);
  const routes = ["/v1/characters/me", "/v1/dashboard", "/v1/economy"];
  const started = performance.now();
  for (let round = 0; round < 14; round++) {
    const outcomes = await Promise.allSettled(Array.from({ length: 6 }, async (_, reader) => {
      const index = reader % 3, route = routes[(round + reader) % 3], at = performance.now();
      const response = await client.request(testPath(route), { headers: { Authorization: `Bearer ${client.players[index].token}` }, signal: deadline });
      const envelope = await response.json(), value = envelope.data ?? envelope;
      if (!response.ok) throw new E2EError("concurrent_read_failed", response.status);
      const actor = state.actors[index];
      const own = route.endsWith("/me") ? value.actor_id === actor : route.endsWith("/dashboard") ?
        value.character?.length === 1 && value.character[0].actor_id === actor :
        value.actors?.some(a => a.id === actor) && value.actors.every(a => a.id === actor || a.owner_id === actor);
      if (!own) throw new E2EError("response_identity_mismatch");
      return { round, reader, route, status: response.status, elapsed_ms: Math.round(performance.now() - at),
        own_data_verified: true, request_id: response.headers.get("x-request-id"), invocation_cache: response.headers.get("x-nusa-invocation-cache") };
    }));
    for (const outcome of outcomes) {
      if (outcome.status === "fulfilled") result.checks.push(outcome.value);
      else throw outcome.reason;
    }
    if (round < 13) await new Promise(resolve => setTimeout(resolve, 1000));
  }
  result.duration_ms = Math.round(performance.now() - started);
  result.successful_reads = result.checks.length;
  result.summary = {};
  for (const route of routes) {
    const values = result.checks.filter(v => v.route === route).map(v => v.elapsed_ms).sort((a, b) => a - b);
    result.summary[route] = { count: values.length, median_ms: values[Math.ceil(values.length * 0.5) - 1], p95_ms: values[Math.ceil(values.length * 0.95) - 1], max_ms: values.at(-1) };
  }
  result.passed = result.successful_reads === result.planned_reads;
} catch (error) { result.error = error instanceof E2EError ? error.code : "bounded_read_concurrency_failed"; }
finally { if (client) await client.logout(); }
result.limitations = "Three identities with six concurrent readers. Not a representative 50–100-player mixed-action load test or long-duration soak. GET may update derived presence/energy through existing server hooks; no asset commands were submitted.";
await writeFile(path.join(root, "artifacts", `v061-hosted-concurrent-reads-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify({ ...result, checks: undefined }, null, 2));
if (!result.passed) process.exitCode = 1;
