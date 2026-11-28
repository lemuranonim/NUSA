import { readFile, writeFile } from "node:fs/promises";
import {
  HostedE2EClient,
  E2EError,
  fingerprint,
  ORIGIN,
} from "./hosted-e2e-client.mjs";

// One checkpointed farm journey on existing dedicated test identities only.
// Separate phases preserve the real five-minute deadline across fresh logins.
const phase = process.argv[2];
if (
  !["--prepare", "--harvest", "--verify"].includes(phase) ||
  process.argv.length !== 3
) {
  throw Error("Use --prepare, --harvest or --verify");
}
const root = new URL("../", import.meta.url);
const checkpointPath = new URL(".data/staging-e2e/farm-checkpoint.json", root);
const reportPath = new URL("artifacts/v08-hosted-farm-e2e.json", root);
const report = {
  checked_at: new Date().toISOString(),
  origin: ORIGIN,
  phase,
  passed: false,
  owner_account_used: false,
};
const fields = [
  "id",
  "plot_id",
  "cycle_id",
  "lease_ends_at",
  "ready_at",
  "paid_minor",
  "output_quantity",
  "quantity",
  "remaining",
  "status",
  "xp",
];
const clean = (value) =>
  Object.fromEntries(
    fields
      .filter((key) => ["number", "string"].includes(typeof value?.[key]))
      .map((key) => [key, value[key]]),
  );
let client;
let state;
try {
  const release = JSON.parse(
    await readFile(
      new URL("artifacts/v08-agriculture-execution.json", root),
      "utf8",
    ),
  );
  if (
    !release.api_updated ||
    !release.frontend_updated ||
    !release.database_applied
  ) {
    throw new E2EError("farm_release_must_be_ready");
  }
  const baseline = JSON.parse(
    await readFile(new URL(".data/staging-e2e/checkpoint.json", root), "utf8"),
  );
  const config = JSON.parse(
    await readFile(new URL(".data/staging-e2e/accounts.json", root), "utf8"),
  );
  try {
    state = JSON.parse(await readFile(checkpointPath, "utf8"));
  } catch (error) {
    if (error.code !== "ENOENT")
      throw new E2EError("farm_checkpoint_unreadable");
    state = {
      format: 1,
      run_id: "farm-v08-518ca059",
      origin: ORIGIN,
      source_sha256: release.source_sha256,
      actors: baseline.actors,
      subjects: baseline.subjects,
      commands: {},
      phase: "new",
    };
  }
  if (
    state.format !== 1 ||
    state.origin !== ORIGIN ||
    state.source_sha256 !== release.source_sha256 ||
    state.actors?.length !== 3 ||
    JSON.stringify(state.actors) !== JSON.stringify(baseline.actors)
  ) {
    throw new E2EError("farm_checkpoint_scope_changed");
  }
  const save = async () =>
    writeFile(checkpointPath, JSON.stringify(state, null, 2) + "\n", {
      mode: 0o600,
    });
  client = new HostedE2EClient({ state, save, apply: phase !== "--verify" });
  await client.login(config);
  for (let player = 0; player < 3; player++) {
    const me = await client.api(player, "/v1/characters/me");
    if (
      me.actor_id !== state.actors[player] ||
      me.residence?.code !== "SUMBERJATI"
    ) {
      throw new E2EError("known_test_character_required");
    }
  }
  async function command(name, player, route, body) {
    const signature = fingerprint(client.players[player].subject, route, body);
    let entry = state.commands[name];
    if (entry && entry.fingerprint !== signature)
      throw new E2EError("farm_command_changed");
    if (entry?.receipt) return entry.receipt;
    entry = {
      fingerprint: signature,
      key: `e2e-${state.run_id}-${name}`,
      status: "intent_saved",
      body,
    };
    state.commands[name] = entry;
    await save();
    const value = clean(await client.api(player, route, body, entry.key));
    entry.status = "recorded";
    entry.receipt = value;
    await save();
    return value;
  }
  async function replay(name, player, route, body) {
    const entry = state.commands[name];
    if (!entry?.receipt) throw new E2EError("farm_receipt_required");
    const value = clean(await client.api(player, route, body, entry.key));
    if (JSON.stringify(value) !== JSON.stringify(entry.receipt))
      throw new E2EError("farm_replay_changed");
  }
  let farm = await client.api(0, "/v1/life/farm");
  if (
    farm.actor_id !== state.actors[0] ||
    farm.rules?.version !== "0.8.0-agriculture.1"
  ) {
    throw new E2EError("farm_read_contract_changed");
  }
  if (phase === "--prepare" && state.phase === "new") {
    if (farm.plots.length && !state.commands.lease)
      throw new E2EError("unexpected_test_plots");
    const life = await client.api(0, "/v1/life");
    if (life.busy) throw new E2EError("test_player_busy");
    state.before ??= {
      xp: life.profile[0].xp,
      grain: farm.home[0].grain_available,
      wallet: farm.home[0].wallet_minor,
    };
    await save();
    const lease = await command("lease", 0, "/v1/life/farm/leases", {});
    await replay("lease", 0, "/v1/life/farm/leases", {});
    farm = await client.api(0, "/v1/life/farm");
    if (state.commands.seed || farm.home[0].grain_available < 1) {
      let purchaseBody = state.commands.seed?.body;
      if (!purchaseBody) {
        const offer = farm.quotes.find((quote) => quote.side === "sell");
        if (
          !offer ||
          offer.price_minor < 1 ||
          offer.price_minor > 100 ||
          offer.quantity < 1
        ) {
          throw new E2EError("bounded_seed_offer_required");
        }
        purchaseBody = {
          actor_id: state.actors[0],
          region_id: farm.home_region_id,
          commodity: "GRAIN",
          side: "buy",
          price_minor: offer.price_minor,
          quantity: 1,
          ioc: true,
        };
      }
      const purchase = await command(
        "seed",
        0,
        "/v1/economy/orders",
        purchaseBody,
      );
      if (purchase.remaining !== 0)
        throw new E2EError("seed_purchase_unfilled");
    }
    const plant = await command("plant", 0, "/v1/life/farm/plant", {
      plot_id: lease.plot_id,
    });
    await replay("plant", 0, "/v1/life/farm/plant", { plot_id: lease.plot_id });
    farm = await client.api(0, "/v1/life/farm");
    state.grain_after_plant = farm.home[0].grain_available;
    state.ready_at = plant.ready_at;
    state.phase = "growing";
    await save();
  }
  if (phase === "--harvest" && state.phase === "growing") {
    if (!Number.isFinite(Date.parse(state.ready_at)))
      throw new E2EError("persisted_deadline_required");
    if (Date.now() < Date.parse(state.ready_at)) {
      report.waiting_for = state.ready_at;
      report.passed = true;
    } else {
      const planted = state.commands.plant.receipt;
      const plot = farm.plots.find(
        (plot) => plot.cycle_id === planted.cycle_id,
      );
      if (!plot && !state.commands.harvest)
        throw new E2EError("persisted_crop_missing");
      const harvestBody = { cycle_id: planted.cycle_id };
      const harvest = await command(
        "harvest",
        0,
        "/v1/life/farm/harvest",
        harvestBody,
      );
      await replay("harvest", 0, "/v1/life/farm/harvest", harvestBody);
      farm = await client.api(0, "/v1/life/farm");
      const life = await client.api(0, "/v1/life");
      if (
        life.profile[0].xp !== state.before.xp + 15 ||
        farm.home[0].grain_available !==
          state.grain_after_plant + harvest.quantity
      ) {
        throw new E2EError("harvest_reward_mismatch");
      }
      state.harvest_verified = true;
      state.phase = "harvested";
      await save();
    }
  }
  if (phase === "--harvest" && state.phase === "harvested") {
    const harvested = state.commands.harvest.receipt;
    const region = farm.home_region_id;
    farm = await client.api(0, "/v1/life/farm");
    // A funded test-player bid supplies demand if the current book has none.
    const demand = await command("buyer-demand", 1, "/v1/economy/orders", {
      actor_id: state.actors[1],
      region_id: region,
      commodity: "GRAIN",
      side: "buy",
      price_minor: 1,
      quantity: harvested.quantity,
    });
    const sale = await command("sell-harvest", 0, "/v1/economy/orders", {
      actor_id: state.actors[0],
      region_id: region,
      commodity: "GRAIN",
      side: "sell",
      price_minor: 1,
      quantity: harvested.quantity,
      ioc: true,
    });
    if (sale.remaining !== 0) throw new E2EError("farm_sale_unfilled");
    // A higher bid may fill the sale first. Release only this run's test escrow.
    await command(
      "cancel-test-demand",
      1,
      `/v1/economy/orders/${demand.id}/cancel`,
      {},
    );
    const foreignBody = { plot_id: state.commands.lease.receipt.plot_id };
    try {
      await client.api(
        1,
        "/v1/life/farm/plant",
        foreignBody,
        `e2e-${state.run_id}-foreign-denied`,
      );
      throw new E2EError("foreign_plot_accepted");
    } catch (error) {
      if (!(error instanceof E2EError) || error.status !== 404) throw error;
    }
    state.ownership_denied = true;
    state.phase = "complete";
    await save();
  }
  if (state.phase === "complete") {
    farm = await client.api(0, "/v1/life/farm");
    const me = await client.api(0, "/v1/characters/me");
    const crop = farm.history.find(
      (crop) => crop.id === state.commands.plant.receipt.cycle_id,
    );
    if (
      farm.home[0].grain_available !== state.grain_after_plant ||
      me.experience !== state.before.xp + 15 ||
      crop?.status !== "harvested"
    ) {
      throw new E2EError("farm_final_state_changed");
    }
    const inspector = await client.api(null, "/v1/economy/inspector");
    if (
      [
        "unbalanced_journals",
        "balance_mismatches",
        "inventory_mismatches",
      ].some((key) => inspector[key] !== 0)
    ) {
      throw new E2EError("farm_integrity_mismatch");
    }
    report.completed = true;
    report.passed = true;
    report.integrity = {
      unbalanced_journals: 0,
      balance_mismatches: 0,
      inventory_mismatches: 0,
    };
  }
  if (
    phase === "--prepare" &&
    ["growing", "harvested", "complete"].includes(state.phase)
  )
    report.passed = true;
  if (phase === "--verify" && state.phase !== "complete")
    report.waiting_for = state.ready_at;
  report.game_phase = state.phase;
  report.ready_at = state.ready_at;
  report.harvest_verified = state.harvest_verified === true;
  report.foreign_plot_denied = state.ownership_denied === true;
  report.commands = Object.fromEntries(
    Object.entries(state.commands).map(([name, entry]) => [
      name,
      { status: entry.status, receipt: entry.receipt },
    ]),
  );
} catch (error) {
  report.error =
    error instanceof E2EError ? error.code : "checkpointed_farm_probe_failed";
} finally {
  if (client) await client.logout();
}
await writeFile(reportPath, JSON.stringify(report, null, 2) + "\n");
console.log(JSON.stringify(report, null, 2));
if (!report.passed) process.exitCode = 1;
