import { readFile, writeFile } from "node:fs/promises";
import { HostedE2EClient, E2EError, ORIGIN } from "./hosted-e2e-client.mjs";

// Read-only contract check using the three existing dedicated staging identities.
const root = new URL("../", import.meta.url);
const report = { checked_at: new Date().toISOString(), origin: ORIGIN, read_only: true, passed: false, players: [] };
let client;
try {
  const release = JSON.parse(await readFile(new URL("artifacts/v08-agriculture-execution.json", root), "utf8"));
  if (!release.api_updated || !release.database_applied) throw new E2EError("farm_api_must_be_ready");
  const baseline = JSON.parse(await readFile(new URL(".data/staging-e2e/checkpoint.json", root), "utf8"));
  const config = JSON.parse(await readFile(new URL(".data/staging-e2e/accounts.json", root), "utf8"));
  const state = { subjects: baseline.subjects, actors: baseline.actors };
  client = new HostedE2EClient({ state, save: async () => {} });
  await client.login(config);
  for (let player = 0; player < 3; player++) {
    const started = Date.now();
    const farm = await client.api(player, "/v1/life/farm");
    if (farm.actor_id !== state.actors[player] || farm.rules?.version !== "0.8.0-agriculture.1" || !Array.isArray(farm.plots)) throw new E2EError("farm_read_contract_mismatch");
    report.players.push({ index: player, identity_verified: true, ruleset: farm.rules.version, plots: farm.plots.length, crops: farm.plots.filter(plot => plot.cycle_id).map(plot => ({ status: plot.crop_status, ready_at: plot.ready_at, output_quantity: plot.output_quantity })), elapsed_ms: Date.now() - started });
  }
  const inspector = await client.api(null, "/v1/economy/inspector");
  const keys = ["unbalanced_journals", "balance_mismatches", "inventory_mismatches"];
  if (keys.some(key => inspector[key] !== 0)) throw new E2EError("farm_integrity_mismatch");
  report.integrity = Object.fromEntries(keys.map(key => [key, inspector[key]]));
  report.passed = true;
} catch (error) {
  report.error = error instanceof E2EError ? error.code : "read_only_farm_probe_failed";
  report.status = error instanceof E2EError ? error.status : 0;
} finally {
  if (client) await client.logout();
}
await writeFile(new URL("artifacts/v08-hosted-farm-probe.json", root), JSON.stringify(report, null, 2) + "\n");
console.log(JSON.stringify(report, null, 2));
if (!report.passed) process.exitCode = 1;
