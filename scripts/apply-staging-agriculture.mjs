// Apply only the reviewed additive farm migration to the fixed NUSA project.
// Credentials stay in the existing private local environment and child env.
import { loadEnvFile } from "node:process";
import { createHash } from "node:crypto";
import { readFile, readdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { root } from "./go.mjs";

const project = "hedaedikezigythywwsj";
const migrationName = "010_agriculture_core.sql";
const directory = path.join(
  root,
  "apps/api/internal/world/postgres/migrations",
);
const planPath = path.join(
  root,
  "artifacts/v08-agriculture-database-plan.json",
);
const mode = process.argv[2];
if (
  process.argv.length !== 3 ||
  !["--plan", "--check", "--apply"].includes(mode)
) {
  throw Error("Use --plan, --check or --apply");
}

const hash = (value) => createHash("sha256").update(value).digest("hex");
// Repository.Migrate hashes json.Marshal(string(sql)), including Go HTML escapes.
function migrationChecksum(sql) {
  const encoded = JSON.stringify(sql)
    .replaceAll("<", "\\u003c")
    .replaceAll(">", "\\u003e")
    .replaceAll("&", "\\u0026")
    .replaceAll("\u2028", "\\u2028")
    .replaceAll("\u2029", "\\u2029");
  return hash(encoded);
}
const migrationSQL = await readFile(
  path.join(directory, migrationName),
  "utf8",
);
const entries = [];
for (const name of (await readdir(directory))
  .filter((name) => /^00[1-9]_.*\.sql$/.test(name))
  .sort()) {
  entries.push({
    name,
    checksum: migrationChecksum(
      await readFile(path.join(directory, name), "utf8"),
    ),
  });
}
if (entries.length !== 9)
  throw Error("Expected nine reviewed prior migrations");
const candidate = {
  migration: migrationName,
  sql_sha256: hash(migrationSQL),
  checksum: migrationChecksum(migrationSQL),
  previous: entries,
};
if (mode === "--plan") {
  const plan = {
    created_at: new Date().toISOString(),
    project_ref: project,
    ...candidate,
    tables: [
      "life.farm_rulesets",
      "life.farm_plots",
      "life.farm_leases",
      "life.crop_cycles",
    ],
    existing_game_rows_updated: false,
    seed_run: false,
    auth_changes: false,
    runtime_groups: ["nusa_api_runtime", "nusa_worker_runtime"],
    scope:
      "Add farm tables, constraints, triggers, restricted policies and one ruleset; record migration checksum.",
    review: "docs/STAGING_AGRICULTURE_REVIEW_V0.8.md",
  };
  await writeFile(planPath, JSON.stringify(plan, null, 2) + "\n");
  console.log(JSON.stringify(plan, null, 2));
  process.exit(0);
}

const plan = JSON.parse(await readFile(planPath, "utf8"));
if (
  plan.project_ref !== project ||
  plan.sql_sha256 !== candidate.sql_sha256 ||
  plan.checksum !== candidate.checksum ||
  JSON.stringify(plan.previous) !== JSON.stringify(candidate.previous)
) {
  throw Error("Migration source differs from the reviewed plan");
}
const result = {
  checked_at: new Date().toISOString(),
  project_ref: project,
  mode,
  ...candidate,
  applied: false,
  seed_run: false,
  credentials_exported: false,
};
try {
  loadEnvFile(path.join(root, ".env.staging.local"));
  const raw = process.env.NUSA_STAGING_MIGRATION_DATABASE_URL;
  const target = new URL(raw);
  const pooler =
    target.hostname === "aws-0-eu-west-1.pooler.supabase.com" &&
    decodeURIComponent(target.username) === `postgres.${project}`;
  const direct =
    target.hostname === `db.${project}.supabase.co` &&
    decodeURIComponent(target.username) === "postgres";
  if (
    !["postgres:", "postgresql:"].includes(target.protocol) ||
    target.pathname !== "/postgres" ||
    target.port !== "5432" ||
    !target.password ||
    !(pooler || direct)
  )
    throw Error("wrong_target");
  const env = {
    ...pgEnvironment(raw),
    PGSSLMODE: "verify-full",
    PGSSLROOTCERT: path.join(root, "deployments/certs/supabase-ca.crt"),
    PGCONNECT_TIMEOUT: "15",
    PGAPPNAME: "nusa-reviewed-agriculture-migration",
    PGOPTIONS: "-c statement_timeout=30000 -c lock_timeout=5000",
  };
  async function query(sql) {
    const { stdout } = await run(
      pgBinary("psql"),
      ["-X", "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", sql],
      { env, windowsHide: true, timeout: 60000, maxBuffer: 150000 },
    );
    return JSON.parse(stdout.trim());
  }
  const snapshotSQL = `SELECT jsonb_build_object(
 'worlds',(SELECT count(*) FROM world.worlds),
 'tick',(SELECT last_tick_no FROM world.worlds WHERE code='NUSA_ALPHA'),
 'characters',(SELECT count(*) FROM game.characters),
 'actors',(SELECT count(*) FROM core.actors),
 'journals',(SELECT count(*) FROM economy.journals),
 'movements',(SELECT count(*) FROM economy.inventory_movements),
 'supply',(SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control),
 'unbalanced_journals',(SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0) j),
 'balance_mismatches',(SELECT count(*) FROM economy.money_accounts a WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries WHERE account_id=a.id)),
 'inventory_mismatches',(SELECT count(*) FROM economy.inventory_balances b WHERE quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket))
 )`;
  const before = await query(`BEGIN READ ONLY; SELECT jsonb_build_object(
 'migrations',(SELECT jsonb_agg(to_jsonb(m) ORDER BY name) FROM world.schema_migrations m),
 'api_group',pg_has_role('nusa_api_staging','nusa_api_runtime','MEMBER'),
 'worker_group',pg_has_role('nusa_worker_staging','nusa_worker_runtime','MEMBER'),
 'farm_tables',(SELECT count(*) FROM pg_tables WHERE schemaname='life' AND tablename IN ('farm_rulesets','farm_plots','farm_leases','crop_cycles')),
 'state',(${snapshotSQL})); ROLLBACK;`);
  result.before = before;
  const existing = new Map(
    before.migrations.map((entry) => [entry.name, entry.checksum]),
  );
  const alreadyApplied = existing.has(migrationName);
  if (
    !before.api_group ||
    !before.worker_group ||
    existing.size !== (alreadyApplied ? 10 : 9) ||
    entries.some((entry) => existing.get(entry.name) !== entry.checksum) ||
    (alreadyApplied && existing.get(migrationName) !== candidate.checksum) ||
    before.farm_tables !== (alreadyApplied ? 4 : 0)
  )
    throw Error("staging_drift");
  const intact = (state) =>
    state.worlds === 1 &&
    state.supply === 10000000 &&
    state.unbalanced_journals === 0 &&
    state.balance_mismatches === 0 &&
    state.inventory_mismatches === 0;
  if (!intact(before.state)) throw Error("prior_invariants_failed");
  if (mode === "--apply" && !alreadyApplied) {
    const backups = (await readdir(path.join(root, "artifacts")))
      .filter((name) => /^v061-game-backup-.*\.json$/.test(name))
      .sort();
    const backupName = backups.at(-1);
    const backup = JSON.parse(
      await readFile(path.join(root, "artifacts", backupName), "utf8"),
    );
    if (
      backup.project_ref !== project ||
      !backup.restore_verified ||
      !backup.temporary_database_removed ||
      backup.error ||
      Date.now() - Date.parse(backup.checked_at) > 86400000 ||
      hash(await readFile(path.join(root, backup.backup_file))) !==
        backup.sha256
    )
      throw Error("recent_verified_backup_required");
    result.backup = `artifacts/${backupName}`;
    const expected = entries
      .map((entry) => `('${entry.name}','${entry.checksum}')`)
      .join(",");
    const sql = `BEGIN;
DO $guard$ BEGIN
 PERFORM pg_advisory_xact_lock(710312026);
 PERFORM id FROM world.worlds WHERE code='NUSA_ALPHA' FOR UPDATE;
 IF (SELECT count(*) FROM world.schema_migrations)<>9 OR EXISTS(
  SELECT 1 FROM (VALUES ${expected}) v(name,checksum)
  LEFT JOIN world.schema_migrations m ON m.name=v.name WHERE m.checksum IS DISTINCT FROM v.checksum)
 THEN RAISE EXCEPTION 'Migration history changed'; END IF;
END $guard$;
CREATE TEMP TABLE nusa_farm_state_before ON COMMIT DROP AS ${snapshotSQL};
${migrationSQL}
INSERT INTO world.schema_migrations(name,checksum) VALUES('${migrationName}','${candidate.checksum}');
DO $guard$ BEGIN
 IF (SELECT * FROM nusa_farm_state_before) IS DISTINCT FROM (${snapshotSQL}) THEN
  RAISE EXCEPTION 'Existing game state changed during migration'; END IF;
END $guard$;
COMMIT;
SELECT jsonb_build_object('applied',true);`;
    await query(sql);
    result.applied = true;
  }
  result.already_applied = alreadyApplied;
  if (mode === "--apply" || alreadyApplied) {
    result.verification =
      await query(`BEGIN READ ONLY; SELECT jsonb_build_object(
 'migration_checksum',(SELECT checksum FROM world.schema_migrations WHERE name='${migrationName}'),
 'rulesets',(SELECT count(*) FROM life.farm_rulesets),
 'plots',(SELECT count(*) FROM life.farm_plots),
 'private_tables',(SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='life' AND c.relname IN ('farm_rulesets','farm_plots','farm_leases','crop_cycles') AND c.relrowsecurity),
 'api_access',has_table_privilege('nusa_api_staging','life.farm_plots','SELECT,INSERT,UPDATE'),
 'worker_access',has_table_privilege('nusa_worker_staging','life.crop_cycles','SELECT'),
 'anon_access',has_table_privilege('anon','life.farm_plots','SELECT'),
 'authenticated_access',has_table_privilege('authenticated','life.farm_plots','SELECT'),
 'state',(${snapshotSQL})); ROLLBACK;`);
    const verified = result.verification;
    result.passed =
      verified.migration_checksum === candidate.checksum &&
      verified.rulesets === 1 &&
      verified.private_tables === 4 &&
      verified.api_access &&
      verified.worker_access &&
      !verified.anon_access &&
      !verified.authenticated_access &&
      intact(verified.state);
  } else result.passed = true;
} catch {
  result.passed = false;
  result.error = "agriculture_migration_check_or_apply_failed";
}
const reportName =
  mode === "--check"
    ? "v08-agriculture-database-check.json"
    : "v08-agriculture-database-execution.json";
await writeFile(
  path.join(root, "artifacts", reportName),
  JSON.stringify(result, null, 2) + "\n",
);
console.log(JSON.stringify(result, null, 2));
if (!result.passed) process.exitCode = 1;
