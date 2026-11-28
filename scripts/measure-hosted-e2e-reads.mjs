import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { HostedE2EClient, E2EError, ORIGIN } from "./hosted-e2e-client.mjs";

// Bounded sequential baseline with the approved test users. Not a load test.
const root = fileURLToPath(new URL("../", import.meta.url));
const result = { checked_at: new Date().toISOString(), target: ORIGIN, scenario: "sequential_3_verified_test_accounts", game_mutations: 0, checks: [], samples_per_route: 20, target_p95_ms: 500 };
let client;
try {
  const state = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/checkpoint.json"), "utf8"));
  const config = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/accounts.json"), "utf8"));
  if (state.origin !== ORIGIN || !/^[a-f0-9-]{36}$/.test(state.region)) throw new E2EError("active_test_world_required");
  client = new HostedE2EClient({ state, save: async () => {}, apply: false });
  await client.login(config);
  const routes = { character: "/v1/characters/me", dashboard: "/v1/dashboard", economy: "/v1/economy", region: `/v1/regions/${state.region}` };
  for (let round = 0; round < 20; round++) {
    for (const [route, pathname] of Object.entries(routes)) {
      const start = performance.now();
      await client.api(round % 3, pathname);
      result.checks.push({ route, elapsed_ms: Math.round(performance.now() - start), request_id: client.state.last_request_id, ...client.lastTiming });
    }
  }
  result.successful_reads = result.checks.length;
  result.summary = {};
  for (const route of Object.keys(routes)) {
    const samples = result.checks.filter(x => x.route === route).map(x => x.elapsed_ms).sort((a, b) => a - b);
    result.summary[route] = { count: samples.length, min_ms: samples[0], median_ms: samples[Math.ceil(samples.length * 0.5) - 1], p95_ms: samples[Math.ceil(samples.length * 0.95) - 1], max_ms: samples.at(-1) };
  }
  result.p95_target_observed = Object.values(result.summary).every(x => x.p95_ms < 500);
  result.invocation_cache = Object.fromEntries(["hit", "miss", "shared", "uncached", "absent"].map(key => [key, result.checks.filter(x => (x.invocation_cache || "absent") === key).length]));
  result.stage_summary = {};
  for (const stage of ["invocation", "upstream", "proxy"]) {
    const values = result.checks.flatMap(x => {
      const match = new RegExp(`(?:^|,\\s*)${stage};dur=([0-9.]+)`).exec(x.server_timing || "");
      return match ? [Number(match[1])] : [];
    }).sort((a, b) => a - b);
    if (values.length) result.stage_summary[stage] = { count: values.length, median_ms: values[Math.ceil(values.length * 0.5) - 1], p95_ms: values[Math.ceil(values.length * 0.95) - 1] };
  }
  result.completed = true;
} catch (error) {
  result.completed = false;
  result.error = error instanceof E2EError ? error.code : "bounded_read_baseline_failed";
} finally { if (client) await client.logout(); }
result.limitations = "80 sequential reads from one operator network, three test accounts, no representative concurrency/soak. Includes client-to-Vercel/WIF/private-API path; not server-only timing.";
await writeFile(path.join(root, "artifacts", `v06-hosted-e2e-read-baseline-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify({ checked_at: result.checked_at, completed: result.completed, error: result.error, successful_reads: result.successful_reads, summary: result.summary, invocation_cache: result.invocation_cache, stage_summary: result.stage_summary, p95_target_observed: result.p95_target_observed, limitations: result.limitations }, null, 2));
if (!result.completed) process.exitCode = 1;
