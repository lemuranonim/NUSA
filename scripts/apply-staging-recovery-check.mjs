// Fixed Supabase NUSA target. --plan is offline; --apply requires approval of
// STAGING_AUTH_RECOVERY_REVIEW_V0.6.1.md. No Auth/game rows or secrets are exported.
import { loadEnvFile } from "node:process";
import { createHash } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { pgBinary, pgEnvironment, run } from "./backup.mjs";
import { root } from "./go.mjs";

const project = "hedaedikezigythywwsj";
const mode = process.argv.slice(2);
if (mode.length !== 1 || !["--plan", "--apply"].includes(mode[0])) throw new Error("Use --plan or --apply");
const source = path.join(root, "deployments/supabase/auth-recovery-check.sql");
const sql = await readFile(source, "utf8");
const hash = createHash("sha256").update(sql).digest("hex");
if (hash !== "547c81a9aa8650474877e9746f84410beaded4e252caf89c71d963d0ea980e79") throw new Error("SQL changed; review the exact source before applying");
const body = /AS \$function\$([\s\S]*?)\$function\$/.exec(sql)?.[1];
if (!body) throw new Error("Expected fixed function source");
const bodyHash = createHash("md5").update(body).digest("hex");
const report = {checked_at:new Date().toISOString(),project_ref:project,sql_sha256:hash,
  function:"core.auth_email_registered(text)",runtime_grantee:"nusa_api_staging",applied:false,
  auth_rows_changed:false,game_rows_changed:false,secrets_exported:false};
if (mode[0] === "--plan") console.log(JSON.stringify({...report,action:"Create scoped boolean Auth email lookup; revoke PUBLIC/anon/authenticated/worker execution; API-only EXECUTE. No table SELECT grants."},null,2));
else {
  try {
    loadEnvFile(path.join(root,".env.staging.local"));
    const raw=process.env.NUSA_STAGING_MIGRATION_DATABASE_URL;
    const target=new URL(raw);
    const pooler=target.hostname==="aws-0-eu-west-1.pooler.supabase.com"&&decodeURIComponent(target.username)===`postgres.${project}`;
    const direct=target.hostname===`db.${project}.supabase.co`&&decodeURIComponent(target.username)==="postgres";
    if(!["postgres:","postgresql:"].includes(target.protocol)||target.pathname!=="/postgres"||target.port!=="5432"||!target.password||!(pooler||direct))throw Error("wrong_target");
    const env={...pgEnvironment(raw),PGSSLMODE:"verify-full",PGSSLROOTCERT:path.join(root,"deployments/certs/supabase-ca.crt"),PGCONNECT_TIMEOUT:"15",PGAPPNAME:"nusa-reviewed-recovery-function",PGOPTIONS:"-c statement_timeout=15000 -c lock_timeout=5000"};
    async function query(text){const {stdout}=await run(pgBinary("psql"),["-X","-q","-A","-t","-v","ON_ERROR_STOP=1","-c",text],{env,windowsHide:true,timeout:30000,maxBuffer:100000});return JSON.parse(stdout.trim());}
    const before=await query(`BEGIN READ ONLY; SELECT jsonb_build_object('exists',to_regprocedure('core.auth_email_registered(text)') IS NOT NULL,'body_hash',(SELECT md5(prosrc) FROM pg_proc WHERE oid=to_regprocedure('core.auth_email_registered(text)'))); ROLLBACK;`);
    if(before.exists&&before.body_hash!==bodyHash)throw Error("existing_function_requires_review");
    if(!before.exists){await run(pgBinary("psql"),["-X","-q","-v","ON_ERROR_STOP=1","-f",source],{env,windowsHide:true,timeout:30000,maxBuffer:100000});report.applied=true;}
    else report.already_applied=true;
    const verified=await query(`BEGIN READ ONLY; SELECT jsonb_build_object(
      'api_execute',has_function_privilege('nusa_api_staging','core.auth_email_registered(text)','EXECUTE'),
      'worker_execute',has_function_privilege('nusa_worker_staging','core.auth_email_registered(text)','EXECUTE'),
      'anon_execute',has_function_privilege('anon','core.auth_email_registered(text)','EXECUTE'),
      'authenticated_execute',has_function_privilege('authenticated','core.auth_email_registered(text)','EXECUTE'),
      'api_auth_select',has_table_privilege('nusa_api_staging','auth.users','SELECT'),
      'worker_auth_select',has_table_privilege('nusa_worker_staging','auth.users','SELECT'),
      'security_definer',prosecdef,'stable',provolatile='s','search_path',proconfig,
      'body_matches',md5(prosrc)='${bodyHash}') FROM pg_proc WHERE oid=to_regprocedure('core.auth_email_registered(text)'); ROLLBACK;`);
    report.permissions=verified;
    report.passed=verified.api_execute&&!verified.worker_execute&&!verified.anon_execute&&!verified.authenticated_execute&&!verified.api_auth_select&&!verified.worker_auth_select&&verified.security_definer&&verified.stable&&verified.body_matches&&JSON.stringify(verified.search_path)==='["search_path=pg_catalog, pg_temp"]';
    if(!report.passed)throw Error("verification_failed");
  } catch {report.passed=false;report.error="reviewed_recovery_function_apply_or_verification_failed";}
  await writeFile(path.join(root,"artifacts/v061-recovery-database-execution.json"),JSON.stringify(report,null,2)+"\n");
  console.log(JSON.stringify(report,null,2));
  if(!report.passed)process.exitCode=1;
}
