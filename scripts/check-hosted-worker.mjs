import { mkdir, writeFile } from "node:fs/promises";

// Read-only evidence from the real Vercel -> WIF -> private API path. No
// credentials, browser session extraction, mutations or database connection.
const origin = "https://nusa-staging.vercel.app";
const args = process.argv.slice(2);
const worker = args.length === 2 && args[0] === "--worker-origin" ? args[1] : undefined;
if (args.length && !worker) throw new Error("Use --worker-origin HTTPS_CANONICAL_WORKER_ORIGIN");
if (worker && worker !== "https://nusa-worker-staging-7cslwwrqeq-ew.a.run.app") {
  throw new Error("Only the fixed NUSA staging worker origin is allowed");
}
const result = { checked_at: new Date().toISOString(), origin, passed: true, checks: [] };
async function read(url, expected, options = {}) {
  const start = performance.now();
  const response = await fetch(url, { ...options, redirect: "error", cache: "no-store", signal: AbortSignal.timeout(30000) });
  const item = { path: new URL(url).pathname, status: response.status, expected,
    elapsed_ms: Math.round(performance.now() - start), request_id: response.headers.get("x-request-id") };
  result.passed &&= response.status === expected;
  result.checks.push(item);
  return { response, item };
}
try {
  const { response, item } = await read(`${origin}/v1/economy/inspector`, 200);
  if (response.ok) {
    const envelope = await response.json();
    const data = envelope.data ?? envelope;
    item.invariants = {};
    for (const key of ["unbalanced_journals", "balance_mismatches", "inventory_mismatches", "pending_outbox"]) {
      item.invariants[key] = data[key] ?? null;
      if (key !== "pending_outbox") result.passed &&= data[key] === 0;
    }
    item.world_tick = envelope.meta?.world_tick ?? null;
    item.cache_control = response.headers.get("cache-control");
    result.passed &&= /private/.test(item.cache_control ?? "") && /no-store/.test(item.cache_control ?? "");
  }
  await read(`${origin}/v1/characters/me`, 401);
  await read(`${origin}/v1/characters/me`, 401, { headers: { Authorization: "Bearer invalid.jwt.test" } });
  await read(`${origin}/v1/admin/operations`, 401);
  await read("https://nusa-api-staging-7cslwwrqeq-ew.a.run.app/health/ready", 403);
  if (worker) await read(`${worker}/health/ready`, 403);
} catch {
  result.passed = false;
  result.error = "read_only_probe_failed";
}
result.limitations = "Aggregate integrity and negative auth snapshot only; no hosted player journey, worker-lag proof or load certification.";
await mkdir(new URL("../artifacts/", import.meta.url), { recursive: true });
const name = `v06-hosted-worker-smoke-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`;
await writeFile(new URL(`../artifacts/${name}`, import.meta.url), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
if (!result.passed) process.exitCode = 1;
