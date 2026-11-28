import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { mkdir } from "node:fs/promises";
import path from "node:path";
import { localPostgres } from "./postgres.mjs";
import { root } from "./go.mjs";
export const run = promisify(execFile);
export function pgBinary(name) { return path.join(process.env.NUSA_PG_BIN || (process.platform === "win32" ? "C:/Program Files/PostgreSQL/18/bin" : ""), name + (process.platform === "win32" ? ".exe" : "")); }
export function pgEnvironment(raw) {
  let url;
  try { url = new URL(raw); } catch { throw Error("Invalid database URL"); }
  if (!["postgres:", "postgresql:"].includes(url.protocol)) throw Error("Invalid database URL");
  return { ...process.env, PGHOST: url.hostname, PGPORT: url.port || "5432", PGUSER: decodeURIComponent(url.username), PGPASSWORD: decodeURIComponent(url.password), PGDATABASE: decodeURIComponent(url.pathname.slice(1)), PGSSLMODE: url.searchParams.get("sslmode") || "require" };
}
export async function backup() {
  const pg = process.env.WORLD_DATABASE_URL ? null : await localPostgres();
  try {
    const directory = path.join(root, ".data", "backups"); await mkdir(directory, { recursive: true });
    const file = path.join(directory, `nusa-${new Date().toISOString().replace(/[:.]/g, "-")}.dump`);
    await run(pgBinary("pg_dump"), ["--format=custom", "--file", file], { env: pgEnvironment(process.env.WORLD_DATABASE_URL || pg.url), windowsHide: true, timeout: 120000 });
    console.log(`Backup saved: ${file}`); return file;
  } finally { if (pg) await pg.stop(); }
}
if (process.argv[1] && path.resolve(process.argv[1]) === path.join(root, "scripts", "backup.mjs")) await backup();
