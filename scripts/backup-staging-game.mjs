import { loadEnvFile } from "node:process";
import { createHash, randomBytes } from "node:crypto";
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { localPostgres } from "./postgres.mjs";
import { root } from "./go.mjs";

const schemas = ["world", "core", "game", "economy", "governance", "governance_private", "social", "life", "communication", "localization", "ops"];
const checkedAt = new Date().toISOString();
const result = { checked_at: checkedAt, project_ref: "hedaedikezigythywwsj", source_read_only: true, schemas,
  includes_supabase_auth: false, encrypted: false, off_device: false, restore_verified: false };
const args = process.argv.slice(2);
if (args.length !== 1 || !["--plan", "--restore-check"].includes(args[0])) throw new Error("Use --plan or --restore-check");
if (args[0] === "--plan") { console.log(JSON.stringify({ ...result, action: "Private local game-schema backup and isolated local restore; never restores over staging or nusa_world." }, null, 2)); }
else {
  let pg, target, localEnv, created = false;
  try {
    loadEnvFile(path.join(root, ".env.staging.runtime.local"));
    const raw = process.env.NUSA_STAGING_WORKER_DATABASE_URL;
    const source = new URL(raw);
    if (!["postgres:", "postgresql:"].includes(source.protocol) || source.hostname !== "aws-0-eu-west-1.pooler.supabase.com" ||
        source.port !== "5432" || source.pathname !== "/postgres" || decodeURIComponent(source.username) !== "nusa_worker_staging.hedaedikezigythywwsj" || !source.password) throw new Error("wrong_source");
    const directory = path.join(root, ".data", "staging-backups");
    await mkdir(directory, { recursive: true, mode: 0o700 });
    if (process.platform === "win32") {
      const { stdout } = await run("whoami.exe", ["/user", "/fo", "csv", "/nh"], { windowsHide: true });
      const sid = stdout.match(/S-1-5-(?:\d+-)*\d+/)?.[0];
      if (!sid) throw new Error("private_owner_required");
      await run("icacls.exe", [directory, "/inheritance:r", "/grant:r", `*${sid}:(OI)(CI)F`, "*S-1-5-18:(OI)(CI)F"], { windowsHide: true });
    } else await chmod(directory, 0o700);
    const file = path.join(directory, `nusa-game-${checkedAt.replaceAll(/[:.]/g, "-")}.dump`);
    const sourceEnv = { ...pgEnvironment(raw), PGSSLMODE: "verify-full", PGSSLROOTCERT: path.join(root, "deployments", "certs", "supabase-ca.crt"),
      PGCONNECT_TIMEOUT: "15", PGAPPNAME: "nusa-staging-game-backup", PGOPTIONS: "-c default_transaction_read_only=on -c statement_timeout=60000 -c lock_timeout=5000" };
    await run(pgBinary("pg_dump"), ["--format=custom", "--no-owner", "--no-privileges", "--enable-row-security", "--file", file, ...schemas.map(s => `--schema=${s}`)],
      { env: sourceEnv, windowsHide: true, timeout: 120000, maxBuffer: 200000 });
    const bytes = await readFile(file);
    result.backup_file = path.relative(root, file).replaceAll("\\", "/");
    result.bytes = bytes.length;
    result.sha256 = createHash("sha256").update(bytes).digest("hex");

    // Rehearsal uses only a newly created loopback DB. Restore TOC omits runtime
    // policies/ACLs, whose referenced cloud roles are not provisioned locally.
    // Schema/data/FKs/triggers are restored; deployment permissions are separate.
    const { stdout: toc } = await run(pgBinary("pg_restore"), ["--list", file], { windowsHide: true, timeout: 10000 });
    const lines = toc.split(/\r?\n/);
    const permission = /;\s+\d+\s+\d+\s+(?:POLICY|ROW SECURITY|ACL|DEFAULT ACL)\s/;
    const filtered = lines.filter(line => !permission.test(line));
    if (lines.some(line => /;\s+\d+\s+\d+\s+TABLE DATA\s+auth\s/.test(line))) throw new Error("auth_scope_not_allowed");
    const list = file + ".restore-list";
    await writeFile(list, filtered.join("\n"));
    result.restore_permissions_omitted = lines.length - filtered.length;
    pg = await localPostgres();
    const local = new URL(pg.url);
    if (local.hostname !== "127.0.0.1" || local.port !== String(pg.port) || local.pathname !== "/nusa_world") throw new Error("local_target_required");
    localEnv = { ...pgEnvironment(pg.url), PGOPTIONS: "-c statement_timeout=60000", PGAPPNAME: "nusa-isolated-restore-check" };
    target = `nusa_restore_check_${Date.now()}_${randomBytes(4).toString("hex")}`;
    await run(pgBinary("createdb"), [target], { env: localEnv, windowsHide: true }); created = true;
    await run(pgBinary("pg_restore"), ["--no-owner", "--no-privileges", "--exit-on-error", "--use-list", list, "--dbname", target, file],
      { env: localEnv, windowsHide: true, timeout: 120000, maxBuffer: 200000 });
    const sql = `SELECT jsonb_build_object(
      'worlds',(SELECT count(*) FROM world.worlds),
      'world_tick',(SELECT last_tick_no FROM world.worlds WHERE code='NUSA_ALPHA'),
      'supply',(SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control),
      'characters',(SELECT count(*) FROM game.characters),
      'journals',(SELECT count(*) FROM economy.journals),
      'unbalanced_journals',(SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0)q),
      'balance_mismatches',(SELECT count(*) FROM economy.money_accounts a WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries WHERE account_id=a.id)),
      'inventory_mismatches',(SELECT count(*) FROM economy.inventory_balances b WHERE b.quantity<>(SELECT COALESCE(sum(quantity_delta),0) FROM economy.inventory_movements m WHERE m.actor_id=b.actor_id AND m.region_id=b.region_id AND m.commodity=b.commodity AND m.bucket=b.bucket)),
      'auth_schema_present',EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='auth'))`;
    const { stdout } = await run(pgBinary("psql"), ["-X", "-At", "-v", "ON_ERROR_STOP=1", "--dbname", target, "-c", sql], { env: localEnv, windowsHide: true, timeout: 60000 });
    result.restored = JSON.parse(stdout.trim());
    result.restore_verified = result.restored.worlds === 1 && result.restored.supply === 10000000 &&
      result.restored.unbalanced_journals === 0 && result.restored.balance_mismatches === 0 && result.restored.inventory_mismatches === 0 && !result.restored.auth_schema_present;
    if (!result.restore_verified) throw new Error("restored_invariants_failed");
  } catch { result.error = "game_backup_or_local_restore_failed"; }
  finally {
    if (created) {
      try {
        if (!/^nusa_restore_check_\d+_[a-f0-9]{8}$/.test(target)) throw new Error("unsafe_target");
        await run(pgBinary("dropdb"), [target], { env: localEnv, windowsHide: true, timeout: 30000 });
        result.temporary_database_removed = true;
      } catch { result.temporary_database_removed = false; result.error = "temporary_restore_cleanup_failed"; }
    }
    if (pg) await pg.stop();
  }
  result.limitations = "Game schemas only; excludes Supabase Auth and cloud runtime permission restoration. Private local copy, not an off-device backup policy or full disaster-recovery certification.";
  await mkdir(path.join(root, "artifacts"), { recursive: true });
  await writeFile(path.join(root, "artifacts", `v061-game-backup-${checkedAt.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(result, null, 2) + "\n");
  console.log(JSON.stringify(result, null, 2));
  if (!result.restore_verified || result.error) process.exitCode = 1;
}
