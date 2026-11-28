import { loadEnvFile } from "node:process";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { root } from "./go.mjs";

// Supplemental SELECT-only evidence for the approved, fixed hosted fixture.
// No application initialization, seed/migration, worker invocation or SQL write.
if (process.argv.length !== 3 || process.argv[2] !== "--read-only") {
  console.log(JSON.stringify({ status: "review_only", network_calls: 0,
    command: "node scripts/audit-hosted-e2e-project.mjs --read-only" }));
  process.exit(0);
}
const projectRef = "hedaedikezigythywwsj";
const projectId = "9e5a2369-f935-51ba-bf61-444aade1289c";
const actorId = "fa382810-7b22-5eda-bbc7-390a052f6c2d";
let result;
try {
  const checkpoint = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/checkpoint.json"), "utf8"));
  if (checkpoint.run_id !== "261102-54caba65" || checkpoint.origin !== "https://nusa-staging.vercel.app" ||
    checkpoint.project_id !== projectId || checkpoint.actors?.[0] !== actorId) throw Error("wrong_fixture");
  loadEnvFile(path.join(root, ".env.staging.runtime.local"));
  const raw = process.env.NUSA_STAGING_WORKER_DATABASE_URL;
  const url = new URL(raw);
  if (!["postgres:", "postgresql:"].includes(url.protocol) || url.pathname !== "/postgres" ||
    url.hostname !== "aws-0-eu-west-1.pooler.supabase.com" ||
    decodeURIComponent(url.username) !== `nusa_worker_staging.${projectRef}` || !url.password) throw Error("wrong_target");
  const sql = `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
WITH p AS (
 SELECT p.* FROM governance.projects p JOIN governance.proposals v ON v.id=p.proposal_id
 JOIN game.characters c ON c.actor_id=v.author_id JOIN world.worlds w ON w.id=p.world_id
 JOIN world.regions r ON r.id=p.region_id
 WHERE p.id='${projectId}' AND v.author_id='${actorId}' AND c.display_name='E2E Farmer 261102'
 AND c.auth_user_id='351fb79c-f608-46bb-81ec-3fa3148ef335' AND w.code='NUSA_ALPHA'
 AND r.code='SUMBERJATI' AND p.template='MARKET_FACILITY'
), refund AS (
 SELECT j.id FROM economy.journals j WHERE j.world_id=(SELECT world_id FROM p)
 AND j.journal_key='gov-refund:${projectId}' AND j.reason='PUBLIC_PROJECT_UNUSED_FUNDS'
), wage AS (
 SELECT j.id FROM economy.journals j WHERE j.world_id=(SELECT world_id FROM p)
 AND j.journal_key='gov-pay:${projectId}:labor' AND j.reason='PUBLIC_CONTRACT_PAYMENT'
)
SELECT jsonb_build_object(
 'checked_at',now(),'read_only',true,'project_ref','${projectRef}','project_id','${projectId}',
 'fixture_count',(SELECT count(*) FROM p),'status',(SELECT status FROM p),
 'finish_at',(SELECT finish_at FROM p),'completed_at',(SELECT completed_at FROM p),
 'world_benefit',(SELECT jsonb_build_object('infrastructure',s.infrastructure,'public_services',s.public_services) FROM world.region_states s JOIN p ON p.region_id=s.region_id),
 'completion_lag_seconds',(SELECT extract(epoch FROM(completed_at-finish_at)) FROM p),
 'completion_events',(SELECT count(*) FROM governance.audit_events WHERE aggregate_id=(SELECT id FROM p) AND event_key='governance.project.completed'),
 'scheduled_jobs',COALESCE((SELECT jsonb_agg(jsonb_build_object('status',status,'due_at',due_at,'completed_at',completed_at,'attempt_count',attempt_count)) FROM ops.scheduled_jobs WHERE aggregate_id=(SELECT id FROM p) AND job_type='scheduled_actions'),'[]'),
 'commitment',(SELECT jsonb_build_object('status',c.status,'ceiling_minor',c.ceiling_minor,'spent_minor',c.spent_minor,'remaining_minor',c.remaining_minor) FROM governance.budget_commitments c JOIN p ON p.id=c.project_id),
 'escrow_balance_minor',(SELECT balance_minor FROM economy.money_accounts WHERE world_id=(SELECT world_id FROM p) AND purpose='escrow:${projectId}'),
 'refund_journals',(SELECT count(*) FROM refund),
 'refund_minor',(SELECT COALESCE(sum(e.amount_minor),0) FROM economy.ledger_entries e JOIN refund r ON r.id=e.journal_id WHERE e.amount_minor>0),
 'labor_payment_journals',(SELECT count(*) FROM wage),
 'labor_payment_minor',(SELECT COALESCE(sum(e.amount_minor),0) FROM economy.ledger_entries e JOIN wage w ON w.id=e.journal_id WHERE e.amount_minor>0),
 'contracts_paid',(SELECT count(*) FROM governance.public_contracts WHERE project_id=(SELECT id FROM p) AND received_at IS NOT NULL AND paid_at IS NOT NULL),
 'materials_paid_minor',(SELECT COALESCE(sum(amount_minor),0) FROM governance.public_contracts WHERE project_id=(SELECT id FROM p) AND received_at IS NOT NULL AND paid_at IS NOT NULL)
);
ROLLBACK;`;
  const { stdout } = await run(pgBinary("psql"), ["-X", "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", sql], {
    env: { ...pgEnvironment(raw), PGSSLMODE: "verify-full",
      PGSSLROOTCERT: path.join(root, "deployments/certs/supabase-ca.crt"), PGCONNECT_TIMEOUT: "15",
      PGAPPNAME: "nusa-e2e-project-readonly-audit", PGOPTIONS: "-c default_transaction_read_only=on -c statement_timeout=15000" },
    windowsHide: true, timeout: 30000, maxBuffer: 40000,
  });
  result = JSON.parse(stdout.trim());
  if (result.fixture_count !== 1) throw Error("fixture_mismatch");
  result.passed = result.status === "completed" && result.completion_events === 1 &&
    result.world_benefit?.infrastructure >= 46 && result.world_benefit?.public_services >= 60 &&
    result.completion_lag_seconds >= 0 && result.commitment?.status === "settled" &&
    result.commitment.ceiling_minor === 40000 && result.commitment.spent_minor === 1625 &&
    result.commitment.remaining_minor === 0 && result.escrow_balance_minor === 0 &&
    result.refund_journals === 1 && result.refund_minor === 38375 &&
    result.labor_payment_journals === 1 && result.labor_payment_minor === 350 &&
    result.contracts_paid === 2 && result.materials_paid_minor === 1275 &&
    result.scheduled_jobs.some(j => j.status === "completed");
  if (result.status !== "completed") result.note = "pending_real_project_deadline";
} catch {
  result = { checked_at: new Date().toISOString(), read_only: true, project_ref: projectRef,
    passed: false, error: "hosted_e2e_project_audit_unavailable" };
}
await writeFile(path.join(root, "artifacts", `v06-hosted-e2e-project-audit-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
if (result.error || result.status === "completed" && !result.passed) process.exitCode = 1;
