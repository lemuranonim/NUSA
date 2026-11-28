import { loadEnvFile } from "node:process";
import path from "node:path";
import { go, root } from "./go.mjs";
loadEnvFile(path.join(root, ".env.staging.local"));
process.env.NUSA_STAGING_CA_CERT_PATH = path.join(root, "deployments", "certs", "supabase-ca.crt");
process.env.NUSA_STAGING_RUNTIME_ENV_PATH = path.join(root, ".env.staging.runtime.local");
process.env.NUSA_STAGING_RUNTIME_ROLES_SQL_PATH = path.join(root, "deployments", "postgres", "runtime-roles.sql");
go(["run", "./cmd/staging-check", ...process.argv.slice(2)]).on("exit", code => { process.exitCode = code ?? 1; });
