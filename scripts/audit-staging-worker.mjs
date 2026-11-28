import { loadEnvFile } from "node:process";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { root } from "./go.mjs";

// Operator-only read audit. Fixed target, existing worker login, verified TLS,
// read-only SQL transaction, aggregates only. No runtime.Open/seed/worker call.
const project = "hedaedikezigythywwsj";
let result;
try {
  loadEnvFile(path.join(root, ".env.staging.runtime.local"));
  const raw = process.env.NUSA_STAGING_WORKER_DATABASE_URL;
  const url = new URL(raw);
  if (!['postgres:', 'postgresql:'].includes(url.protocol) || url.pathname !== "/postgres" ||
      url.hostname !== "aws-0-eu-west-1.pooler.supabase.com" ||
      decodeURIComponent(url.username) !== `nusa_worker_staging.${project}` || !url.password) {
    throw new Error("wrong_target");
  }
  const sql = `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
WITH w AS (SELECT id,last_tick_no FROM world.worlds WHERE code='NUSA_ALPHA')
SELECT jsonb_build_object(
 'checked_at',now(),'project_ref','${project}','read_only',true,
 'world_count',(SELECT count(*) FROM w),
 'world_tick',(SELECT last_tick_no FROM w),
 'money_supply_minor',(SELECT sum(balance_minor) FROM economy.money_accounts WHERE world_id=(SELECT id FROM w) AND NOT monetary_control),
 'jobs',COALESCE((SELECT jsonb_agg(to_jsonb(t)) FROM (SELECT job_type,status,count(*) AS count,max(completed_at) AS latest_completed_at FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) GROUP BY job_type,status ORDER BY job_type,status)t),'[]'::jsonb),
 'due_jobs',(SELECT count(*) FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) AND due_at<=now() AND status IN ('pending','retryable_failed','leased')),
 'oldest_due_seconds',(SELECT COALESCE(GREATEST(0,floor(extract(epoch FROM (now()-min(due_at))))),0) FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) AND due_at<=now() AND status IN ('pending','retryable_failed','leased')),
 'expired_job_leases',(SELECT count(*) FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) AND status='leased' AND lease_expires_at<=now()),
 'terminal_failed_jobs',(SELECT count(*) FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) AND status='terminal_failed'),
 'core_outbox_pending',(SELECT count(*) FROM core.outbox_events WHERE world_id=(SELECT id FROM w) AND published_at IS NULL),
 'oldest_core_outbox_seconds',(SELECT COALESCE(GREATEST(0,floor(extract(epoch FROM (now()-min(occurred_at))))),0) FROM core.outbox_events WHERE world_id=(SELECT id FROM w) AND published_at IS NULL),
 'economy_outbox_pending',(SELECT count(*) FROM economy.outbox_events WHERE world_id=(SELECT id FROM w) AND published_at IS NULL),
 'latest_world_job_completed_at',(SELECT max(completed_at) FROM ops.scheduled_jobs WHERE world_id=(SELECT id FROM w) AND job_type='world_tick' AND status='completed')
);
ROLLBACK;`;
  const env = {
    ...pgEnvironment(raw), PGSSLMODE: "verify-full",
    PGSSLROOTCERT: path.join(root, "deployments", "certs", "supabase-ca.crt"),
    PGCONNECT_TIMEOUT: "15", PGAPPNAME: "nusa-staging-readonly-worker-audit",
    PGOPTIONS: "-c default_transaction_read_only=on -c statement_timeout=15000",
  };
  const { stdout } = await run(pgBinary("psql"), ["-X", "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", sql], {
    env, windowsHide: true, timeout: 30000, maxBuffer: 100000,
  });
  result = JSON.parse(stdout.trim());
  result.passed = result.world_count === 1 && result.money_supply_minor === 10000000 &&
    result.terminal_failed_jobs === 0 && result.expired_job_leases === 0 && result.oldest_due_seconds <= 90 &&
    result.oldest_core_outbox_seconds <= 90;
} catch {
  // No driver stderr, process env, DSN or credentials in diagnostic artifacts.
  result = { checked_at: new Date().toISOString(), project_ref: project, read_only: true,
    passed: false, error: "staging_worker_audit_unavailable" };
}
const directory = path.join(root, "artifacts");
await mkdir(directory, { recursive: true });
const name = `v06-staging-worker-audit-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`;
await writeFile(path.join(directory, name), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
if (!result.passed) process.exitCode = 1;
