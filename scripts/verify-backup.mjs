import { localPostgres } from "./postgres.mjs";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { stat } from "node:fs/promises";
import path from "node:path";
const file = path.resolve(process.argv[2] || "");
if (!file.endsWith(".dump") || !(await stat(file)).isFile()) throw Error("Pass a PostgreSQL custom-format .dump file");
if (process.env.WORLD_DATABASE_URL) throw Error("Restore rehearsal is local only; remote restore requires an operator runbook");
const pg = await localPostgres(), env = pgEnvironment(pg.url);
const target = `nusa_restore_check_${Date.now()}`;
let created = false;
try {
  await run(pgBinary("createdb"), [target], { env, windowsHide: true }); created = true;
  await run(pgBinary("pg_restore"), ["--no-owner", "--no-privileges", "--exit-on-error", "--dbname", target, file], { env, windowsHide: true, timeout: 120000 });
  const sql = `SELECT json_build_object('worlds',(SELECT count(*) FROM world.worlds),'supply',(SELECT sum(balance_minor) FROM economy.money_accounts WHERE NOT monetary_control),'unbalanced_journals',(SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries GROUP BY journal_id HAVING sum(amount_minor)<>0)q),'balance_mismatches',(SELECT count(*) FROM economy.money_accounts a WHERE balance_minor<>(SELECT COALESCE(sum(amount_minor),0) FROM economy.ledger_entries WHERE account_id=a.id)))`;
  const result = await run(pgBinary("psql"), ["--dbname", target, "-Atc", sql], { env, windowsHide: true });
  const value = JSON.parse(result.stdout); if (value.worlds !== 1 || value.unbalanced_journals !== 0 || value.balance_mismatches !== 0) throw Error("Restored invariants failed");
  console.log(JSON.stringify({ restore_verified: true, ...value }));
} finally {
  if (created) { if (!/^nusa_restore_check_\d+$/.test(target)) throw Error("Unsafe restore target"); await run(pgBinary("dropdb"), ["--force", target], { env, windowsHide: true }); }
  await pg.stop();
}
