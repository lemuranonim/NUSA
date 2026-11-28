import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { HostedE2EClient, E2EError, ORIGIN } from "./hosted-e2e-client.mjs";

// Existing, approved test identities only. No game mutations or browser tokens.
const root = fileURLToPath(new URL("../", import.meta.url));
const result = { checked_at: new Date().toISOString(), target: ORIGIN, read_only_game: true, passed: true, checks: [] };
let client;
try {
  const state = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/checkpoint.json"), "utf8"));
  const config = JSON.parse(await readFile(path.join(root, ".data/staging-e2e/accounts.json"), "utf8"));
  if (state.origin !== ORIGIN || state.actors?.length !== 3 || !state.production?.id) throw new E2EError("active_test_production_required");
  client = new HostedE2EClient({ state, save: async () => {}, apply: false });
  await client.login(config);
  for (let index = 0; index < 3; index++) {
    const character = await client.api(index, "/v1/characters/me");
    const economy = await client.api(index, "/v1/economy");
    const actor = state.actors[index];
    const correctActor = character.actor_id === actor && character.residence?.code === "SUMBERJATI";
    const onlyOwnedWallets = economy.actors.every(a => a.id === actor || a.owner_id === actor);
    // This fixed negative GET is deliberately outside the mutation client's
    // admin-path guard: exercise the server's permission check with a normal
    // test JWT. It cannot grant access, mutate game state or select a URL.
    const operations = await fetch(ORIGIN + "/v1/admin/operations", {
      headers: { Authorization: `Bearer ${client.players[index].token}` },
      redirect: "error", cache: "no-store", signal: AbortSignal.timeout(25000),
    });
    const operationsDenied = operations.status === 403;
    await operations.body?.cancel();
    const freshEnergy = value => Number.isInteger(value.energy) && value.energy >= 0 && value.energy <= 100 &&
      Number.isFinite(Date.parse(value.energy_as_of)) && Math.abs(Date.now() - Date.parse(value.energy_as_of)) < 30000;
    const dashboard = await client.api(index, "/v1/dashboard");
    const life = await client.api(index, "/v1/life");
    const dashboardProfile = dashboard.character?.find(p => p.actor_id === actor);
    const lifeProfile = life.profile?.find(p => p.actor_id === actor);
    const energyReadContract = freshEnergy(character) && dashboardProfile && lifeProfile &&
      freshEnergy(dashboardProfile) && freshEnergy(lifeProfile);
    result.passed &&= correctActor && onlyOwnedWallets && operationsDenied && !!energyReadContract;
    result.checks.push({ test_player: index, actor_id: actor, same_character_after_new_login: correctActor,
      only_owned_wallets: onlyOwnedWallets, operations_status: operations.status,
      character_dashboard_life_energy_contract: !!energyReadContract,
      energy: character.energy, experience: character.experience,
      cash_minor: economy.actors.find(a => a.id === actor)?.balance_minor });
  }
  const ownJob = await client.api(0, `/v1/economy/production-jobs/${state.production.id}`);
  result.checks.push({ production_id: ownJob.id, own_production_visible: ownJob.id === state.production.id, status: ownJob.status });
  for (const index of [1, 2]) {
    let status = 200;
    try { await client.api(index, `/v1/economy/production-jobs/${state.production.id}`); }
    catch (error) { if (!(error instanceof E2EError)) throw error; status = error.status; }
    result.passed &&= status === 404;
    result.checks.push({ test_player: index, other_players_production_status: status });
  }
  result.limitation = "Verified provider login and server ownership across fresh sessions; this is not physical cross-device browser UI certification.";
} catch (error) {
  result.passed = false;
  result.error = error instanceof E2EError ? error.code : "bounded_read_probe_failed";
} finally {
  if (client) await client.logout();
}
await writeFile(path.join(root, "artifacts", `v06-hosted-e2e-boundaries-${result.checked_at.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(result, null, 2) + "\n");
console.log(JSON.stringify(result, null, 2));
if (!result.passed) process.exitCode = 1;
