import { writeFile } from "node:fs/promises";
import { randomUUID } from "node:crypto";

// Fixed staging target. Eligibility probes only: no email SDK, password,
// credential read, Auth account creation or game command.
const origin = "https://nusa-staging.vercel.app";
const missing = `nusa-recovery-${randomUUID()}@example.invalid`;
const report = { checked_at: new Date().toISOString(), origin, passed: true,
  emails_sent: 0, passwords_changed: 0, game_commands: 0, checks: [] };
async function probe(name, expected, email, options = {}) {
  const started = performance.now();
  const response = await fetch(origin + "/v1/auth/recovery-check", {
    method: "POST", headers: { "Content-Type": "application/json", Origin: origin },
    body: JSON.stringify({ email }), redirect: "error", cache: "no-store",
    signal: AbortSignal.timeout(30000), ...options,
  });
  const body = await response.json().catch(() => ({}));
  const item = { name, status: response.status, expected, code: body.error?.code ?? null,
    registered: body.data?.registered === true, elapsed_ms: Math.round(performance.now() - started),
    cache_control: response.headers.get("cache-control"), request_id: response.headers.get("x-request-id") };
  item.passed = (Array.isArray(expected) ? expected : [expected]).includes(response.status);
  if (expected === 200) item.passed &&= item.registered;
  if (expected === 404) item.passed &&= item.code === "ACCOUNT_NOT_REGISTERED";
  if (expected === 429) item.passed &&= item.code === "RATE_LIMITED" && response.headers.get("retry-after") === "60";
  if ([200, 404, 429].includes(expected)) item.passed &&= /no-store/.test(item.cache_control ?? "");
  report.passed &&= item.passed;
  report.checks.push(item);
}
try {
  await probe("existing_approved_test_identity", 200, "nusa-e2e-a-20261102@example.invalid");
  await probe("unknown_email_first", 404, missing);
  await probe("unknown_email_second", 404, missing);
  await probe("unknown_email_third", 404, missing);
  await probe("per_email_limit_fourth", 429, missing);
  await probe("invalid_email", 400, "invalid");
  await probe("untrusted_origin", 403, missing, {
    headers: { "Content-Type": "application/json", Origin: "https://untrusted.example.invalid" },
  });
  // The application's catch-all may hide unsupported methods with 404; both
  // rejection statuses are valid, and neither may reveal registration data.
  await probe("method_rejected", [404, 405], undefined, { method: "GET", body: undefined });
} catch {
  report.passed = false;
  report.error = "bounded_recovery_probe_failed";
}
report.limitation = "Eligibility and HTTP boundaries only; real password entry and final live success UI remain owner verification.";
const artifact = `v061-hosted-recovery-${report.checked_at.replaceAll(/[:.]/g, "-")}.json`;
await writeFile(new URL(`../artifacts/${artifact}`, import.meta.url), JSON.stringify(report, null, 2) + "\n");
console.log(JSON.stringify(report, null, 2));
if (!report.passed) process.exitCode = 1;
