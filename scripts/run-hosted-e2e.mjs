import { randomBytes } from "node:crypto";
import { mkdir, open, readFile, rename, unlink, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { E2EError, HostedE2EClient, ORIGIN, NAMES, validateAccounts } from "./hosted-e2e-client.mjs";

const root = fileURLToPath(new URL("../", import.meta.url));
const directory = path.join(root, ".data", "staging-e2e");
const stateFile = path.join(directory, "checkpoint.json");
const args = process.argv.slice(2);
const apply = args.length === 1 && args[0] === "--apply";
if (args.length && !apply) throw new E2EError("use_apply_or_no_arguments");
if (!apply) {
  console.log(JSON.stringify({ status: "review_only", target: ORIGIN, accounts: 3, network_calls: 0,
    command: "node scripts/run-hosted-e2e.mjs --apply", plan: "docs/STAGING_E2E_REVIEW_V0.6.md",
    note: "Only after approved account creation and gameplay test. Each invocation stops at the next real deadline; rerun resumes the same checkpoints." }, null, 2));
  process.exit(0);
}
await mkdir(directory, { recursive: true });
let lock;
try { lock = await open(path.join(directory, "running.lock"), "wx", 0o600); }
catch { console.error("e2e_already_running_or_stale_lock_review_local_process"); process.exit(1); }
let state, client;
const report = { checked_at: new Date().toISOString(), target: ORIGIN, status: "started", gdd_complete: false };
async function save() {
  const next = stateFile + ".next";
  await writeFile(next, JSON.stringify(state, null, 2) + "\n", { mode: 0o600 });
  await rename(next, stateFile);
}
function expect(value, code) { if (!value) throw new E2EError(code); }
function pending(stage, due) {
  state.stage = stage; state.next_due_at = due ?? null;
  report.status = "pending_deadline"; report.stage = stage; report.next_due_at = due ?? null;
}
async function economy(i = 0) { return client.api(i, "/v1/economy"); }
function cash(view, actor) { return view.actors?.find(a => a.id === actor)?.balance_minor; }
function quantity(view, actor, commodity) {
  return (view.inventory ?? []).filter(x => x.actor_id === actor && x.commodity === commodity && x.bucket === "available").reduce((n, x) => n + x.quantity, 0);
}
async function audit() {
  const v = await client.api(null, "/v1/economy/inspector");
  for (const k of ["unbalanced_journals", "balance_mismatches", "inventory_mismatches"]) expect(v[k] === 0, "world_integrity_failed");
  state.invariants = Object.fromEntries(["unbalanced_journals", "balance_mismatches", "inventory_mismatches", "pending_outbox"].map(k => [k, v[k]]));
}
async function run() {
  const config = JSON.parse(await readFile(path.join(directory, "accounts.json"), "utf8"));
  validateAccounts(config);
  try { state = JSON.parse(await readFile(stateFile, "utf8")); }
  catch (error) {
    if (error.code !== "ENOENT") throw new E2EError("checkpoint_unreadable_do_not_reset");
    state = { format: 1, run_id: "261102-" + randomBytes(4).toString("hex"), origin: ORIGIN, commands: {}, checks: {} };
    await save();
  }
  expect(state.format === 1 && state.origin === ORIGIN && /^261102-[a-f0-9]{8}$/.test(state.run_id), "wrong_checkpoint");
  client = new HostedE2EClient({ state, save, apply: true });
  await client.login(config);
  await audit();
  state.actors ??= [];
  for (let i = 0; i < 3; i++) {
    let character;
    try { character = await client.api(i, "/v1/characters/me"); }
    catch (e) { if (e.status !== 404 || e.code !== "character_not_created") throw e; }
    if (!character) {
      await client.command(`character-${i}`, i, "/v1/characters", { world_code: "NUSA_ALPHA", display_name: NAMES[i], residence_region_code: "SUMBERJATI" });
      character = await client.api(i, "/v1/characters/me");
    }
    expect(character.display_name === NAMES[i] && character.residence?.code === "SUMBERJATI", "unexpected_existing_character_do_not_modify");
    if (state.actors[i]) expect(state.actors[i] === character.actor_id, "test_actor_changed");
    state.actors[i] = character.actor_id;
    if (state.region) expect(state.region === character.residence.region_id, "test_residency_changed");
    state.region = character.residence.region_id;
  }
  state.checks.characters = "passed";
  await save();
  const [farmer, buyer, member] = state.actors;
  let view = await economy();
  if (!state.work) {
    if (!state.work_request) {
      const jobs = await client.api(null, "/v1/economy/jobs");
      const employer = jobs.jobs?.find(j => j.region_id === state.region && j.available_positions > 0);
      expect(employer, "no_legitimate_work_available");
      state.wage_before = cash(view, farmer);
      state.work_request = { employer_id: employer.id };
      await save();
    }
    state.work = await client.command("work", 0, "/v1/economy/work", state.work_request);
    await save();
  }
  const work = view.work?.find(w => w.id === state.work.id);
  if (work?.status !== "completed") { pending("wage", state.work.finish_at ?? state.work.ends_at ?? work?.ends_at); return; }
  if (!state.checks.wage) {
    expect(cash(view, farmer) === state.wage_before + state.work.wage_minor, "wage_not_exactly_once");
    const before = cash(view, farmer);
    await client.replay("work", 0, "/v1/economy/work", state.work_request);
    view = await economy();
    expect(cash(view, farmer) === before, "wage_replay_changed_cash");
    const wages = view.ledger?.filter(j => j.reason === "EMPLOYMENT_WAGE" && j.actor_id === farmer && j.amount_minor === state.work.wage_minor) ?? [];
    expect(wages.length === 1, "wage_journal_not_unique");
    state.checks.wage = "passed";
    await save();
  }
  state.business ??= await client.command("farm", 0, "/v1/economy/businesses", { name: "E2E Farm 261102", region_id: state.region, recipe: "GRAIN" });
  await save();
  const rules = await client.api(null, "/v1/economy/recipes");
  const grain = rules.recipes?.find(r => r.code === "GRAIN");
  expect(grain && grain.water > 0, "grain_recipe_changed_review_test");
  // GRAIN's current natural-resource recipe has no purchased inventory input.
  // Record the gap explicitly; do not label a FOOD journey or unused purchase
  // as proof of buying/consuming GRAIN ingredients.
  state.checks.purchased_grain_input = grain.input ? "requires_recipe_review" : "not_implemented_resource_recipe";
  state.production ??= await client.command("grain", 0, "/v1/economy/production", { business_id: state.business.id, batches: 1 });
  await save();
  const job = await client.api(0, `/v1/economy/production-jobs/${state.production.id}`);
  const production = Array.isArray(job) ? job[0] : job;
  if (production?.status !== "completed") { pending("grain_production", state.production.finish_at); return; }
  state.checks.grain_production = "passed";
  view = await economy();
  if (!state.sale) {
    if (!state.sale_request) {
      const output = state.production.output_quantity;
      expect(Number.isSafeInteger(output) && output > 0 && quantity(view, state.business.id, "GRAIN") >= output, "grain_output_missing");
      const buyerView = await economy(1);
      state.buyer_grain_before = quantity(buyerView, buyer, "GRAIN");
      state.buyer_cash_before = cash(buyerView, buyer);
      state.sale_request = { actor_id: state.business.id, region_id: state.region, commodity: "GRAIN", side: "sell", price_minor: 1, quantity: output, ioc: false };
      await save();
    }
    state.sale = await client.command("grain-sell", 0, "/v1/economy/orders", state.sale_request);
    await save();
  }
  state.purchase ??= await client.command("grain-buy", 1, "/v1/economy/orders", { actor_id: buyer, region_id: state.region, commodity: "GRAIN", side: "buy", price_minor: 1, quantity: state.production.output_quantity, ioc: true });
  await save();
  const buyerView = await economy(1);
  view = await economy();
  expect(quantity(buyerView, buyer, "GRAIN") === state.buyer_grain_before + state.production.output_quantity, "buyer_did_not_receive_grain");
  expect(cash(buyerView, buyer) === state.buyer_cash_before - state.production.output_quantity, "buyer_payment_mismatch");
  expect(quantity(view, state.business.id, "GRAIN") === 0, "produced_grain_not_sold");
  state.checks.trade = "passed";
  state.organization ??= await client.command("cooperative", 0, "/v1/social/organizations", { name: "E2E Cooperative 261102", description: "Authorized hosted E2E test", organization_type: "cooperative", scope: "region", capacity: 20 });
  await save();
  const org = state.organization.id;
  for (const i of [1, 2]) {
    await client.command(`join-${i}`, i, `/v1/social/organizations/${org}/join`, {});
    await client.command(`approve-${i}`, 0, `/v1/social/organizations/${org}/members/${state.actors[i]}/approve`, {});
  }
  await client.command("contribute", 0, `/v1/social/organizations/${org}/contributions`, { quantity: 100 });
  const organization = await client.api(0, `/v1/social/organizations/${org}`);
  expect(organization.members?.filter(m => m.status === "active").length === 3 && organization.cash_minor === 100, "cooperative_members_or_contribution_missing");
  state.checks.cooperative = "passed";
  state.decision ??= await client.command("decision", 0, `/v1/social/organizations/${org}/decisions`, { kind: "GOVERNANCE_PROPOSAL", parameters: { template_code: "MARKET_FACILITY" } });
  await save();
  for (const i of [0, 1]) await client.command(`vote-${i}`, i, `/v1/social/decisions/${state.decision.id}/votes`, { approve: true });
  if (!state.proposal) {
    if (state.public_services_before === undefined) {
      const region = await client.api(null, `/v1/regions/${state.region}`);
      state.public_services_before = region.state.public_services;
      await save();
    }
    state.proposal = await client.command("forward", 2, `/v1/social/decisions/${state.decision.id}/execute`, {});
    await save();
  }
  expect(state.proposal.proposal_id, "governance_proposal_not_created");
  state.checks.proposal_mandate = "passed";
  const governance = await client.api(0, `/v1/governance?region_id=${state.region}`);
  const proposal = governance.proposals?.find(p => p.id === state.proposal.proposal_id);
  const project = governance.projects?.find(p => p.proposal_id === state.proposal.proposal_id);
  state.proposal_status = proposal?.status ?? "not_visible";
  state.project_status = project?.status ?? "not_created";
  if (project) {
    state.project_progress = {
      materials_consumed: project.materials_consumed, labor_units: project.labor_units,
      wage_minor: project.wage_minor, ceiling_minor: project.ceiling_minor,
      procurement_closes_at: project.procurement_closes_at, finish_at: project.finish_at,
      construction_started_at: project.construction_started_at, completed_at: project.completed_at,
      requirements: project.requirements,
      contracts: project.bids?.map(b => ({ commodity: b.commodity, quantity: b.quantity,
        unit_price_minor: b.unit_price_minor, received: !!b.received_at, paid: !!b.paid_at })),
    };
    if (state.infrastructure_before === undefined && project.status !== "completed") {
      const beforeEffect = await client.api(null, `/v1/regions/${state.region}`);
      state.infrastructure_before = beforeEffect.state.infrastructure;
    }
  }
  expect(!["rejected", "cancelled", "expired"].includes(proposal?.status) && !["cancelled", "suspended"].includes(project?.status), "public_procedure_did_not_approve_test_project");
  if (!project || project.status !== "completed") {
    if (project) state.project_id = project.id;
    pending("public_project", project?.finish_at ?? project?.procurement_closes_at ?? null);
    return;
  }
  state.project_id = project.id;
  expect(project.materials_consumed === true && project.labor_units > 0 && project.requirements?.length > 0 && project.bids?.some(b => b.received_at && b.paid_at), "project_procurement_proof_missing");
  expect(project.requirements.every(r => project.bids.filter(b => b.commodity === r.commodity && b.received_at && b.paid_at)
    .reduce((n, b) => n + b.quantity, 0) >= r.quantity), "project_material_not_fully_received_and_paid");
  const histories = governance.audit?.filter(a => a.aggregate_id === project.id || a.aggregate_id === proposal.id) ?? [];
  expect(histories.filter(a => a.aggregate_id === project.id && a.event_key === "governance.project.completed").length === 1, "project_completion_history_not_unique");
  const finish = Date.parse(project.finish_at), completed = Date.parse(project.completed_at);
  expect(Number.isFinite(finish) && Number.isFinite(completed) && completed >= finish, "project_completion_deadline_proof_missing");
  state.project_deadline = { finish_at: project.finish_at, completed_at: project.completed_at,
    completion_lag_seconds: Math.round((completed - finish) / 1000) };
  const region = await client.api(null, `/v1/regions/${state.region}`);
  expect(region.state.public_services >= Math.min(100, state.public_services_before + 5), "world_benefit_not_visible");
  expect(state.infrastructure_before !== undefined && region.state.infrastructure >= Math.min(100, state.infrastructure_before + 1), "infrastructure_benefit_not_visible");
  state.world_benefit = { before: state.public_services_before, after: region.state.public_services,
    infrastructure_before: state.infrastructure_before, infrastructure_after: region.state.infrastructure, project_id: project.id };
  await client.replay("forward", 2, `/v1/social/decisions/${state.decision.id}/execute`, {});
  const afterReplay = await client.api(null, `/v1/regions/${state.region}`);
  expect(afterReplay.state.public_services === region.state.public_services && afterReplay.state.infrastructure === region.state.infrastructure, "mandate_replay_changed_world");
  state.checks.mandate_replay = "passed";
  state.checks.project_procurement = "passed";
  state.checks.project_completion = "passed";
  const dashboard = await client.api(0, "/v1/dashboard");
  expect(dashboard.character?.some(p => p.actor_id === farmer && p.region_id === state.region) &&
    dashboard.features?.economy && dashboard.features?.governance && dashboard.features?.community, "dashboard_character_or_features_missing");
  state.checks.dashboard_history = "passed";
  await audit();
  state.stage = "core_journey_completed_with_acceptance_gaps";
  state.next_due_at = null;
  report.status = state.stage;
  // Cross-device UI and the purchased-input GRAIN design remain separate gates.
}
try {
  await run();
  await audit();
  await save();
} catch (e) {
  report.status = "failed";
  report.error = e instanceof E2EError ? e.code : "local_e2e_setup_or_execution_failed";
  report.http_status = e instanceof E2EError ? e.status : 0;
  process.exitCode = 1;
} finally {
  if (client) await client.logout();
  if (state) {
    report.run_id = state.run_id; report.stage = state.stage; report.checks = state.checks;
    report.invariants = state.invariants; report.request_id = state.last_request_id;
    report.actor_ids = state.actors; report.project_id = state.project_id;
    report.proposal_status = state.proposal_status; report.project_status = state.project_status;
    report.project_progress = state.project_progress;
    report.project_deadline = state.project_deadline;
    report.world_benefit = state.world_benefit;
  }
  await mkdir(path.join(root, "artifacts"), { recursive: true });
  await writeFile(path.join(root, "artifacts", `v06-hosted-e2e-${report.checked_at.replaceAll(/[:.]/g, "-")}.json`), JSON.stringify(report, null, 2) + "\n");
  console.log(JSON.stringify(report, null, 2));
  await lock.close();
  await unlink(path.join(directory, "running.lock"));
}
