import { loadEnvFile } from "node:process";
import { cp, mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import path from "node:path";
import { go, root } from "./go.mjs";

const label = process.argv[2];
if (process.argv.length !== 3 || !["baseline", "candidate"].includes(label)) {
  console.log("Read-only operator diagnostic. Use profile-staging-reads.mjs baseline|candidate. No network connection made.");
  process.exit(0);
}
let modulePath = path.join(root, "apps/api");
if (label === "baseline") {
  // Copy only files from the immutable, verified source manifest. Never alter
  // the historical source bundle or include environment/runtime credentials.
  const snapshot = path.join(root, "artifacts/staging-source-9860a5b7951f2be5");
  const manifest = JSON.parse(await readFile(path.join(snapshot, "manifest.json"), "utf8"));
  const destination = path.join(root, ".tools/tmp/read-profile-baseline-9860a5b7951f2be5");
  for (const entry of manifest.bundles.api.entries.filter(x => x.path.startsWith("apps/api/"))) {
    const source = path.join(snapshot, "api", entry.path);
    if (createHash("sha256").update(await readFile(source)).digest("hex") !== entry.sha256) throw Error("Baseline source checksum mismatch");
    const target = path.join(destination, entry.path);
    await mkdir(path.dirname(target), { recursive: true });
    await cp(source, target);
  }
  modulePath = path.join(destination, "apps/api");
  await mkdir(path.join(modulePath, "cmd/read-profile"), { recursive: true });
  await cp(path.join(root, "apps/api/cmd/read-profile/main.go"), path.join(modulePath, "cmd/read-profile/main.go"));
}
loadEnvFile(path.join(root, ".env.staging.runtime.local"));
const child = go(["run", "./cmd/read-profile", "--label=" + label], {
  cwd: modulePath, stdio: ["ignore", "pipe", "pipe"],
  env: { NUSA_STAGING_PROFILE_DATABASE_URL: process.env.NUSA_STAGING_WORKER_DATABASE_URL,
    NUSA_STAGING_CA_CERT_PATH: path.join(root, "deployments/certs/supabase-ca.crt"),
    NUSA_STAGING_E2E_CHECKPOINT_PATH: path.join(root, ".data/staging-e2e/checkpoint.json") },
});
let output = "", errorOutput = "";
child.stdout.on("data", data => { output += data; });
child.stderr.on("data", data => { errorOutput += data; });
const code = await new Promise(resolve => { child.on("exit", resolve); child.on("error", () => resolve(1)); });
if (code !== 0) {
  const match = errorOutput.match(/staging_read_profile_[a-z_]+/);
  console.error(match?.[0] ?? "staging_read_profile_execution_failed");
  process.exitCode = 1;
} else {
  const result = JSON.parse(output);
  const filename = `v06-staging-read-profile-${label}-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`;
  await writeFile(path.join(root, "artifacts", filename), JSON.stringify(result, null, 2) + "\n");
  console.log(JSON.stringify(result, null, 2));
}
