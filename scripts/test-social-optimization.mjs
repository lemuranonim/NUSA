import { cp, mkdir, readFile, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import path from "node:path";
import { localPostgres } from "./postgres.mjs";
import { go, root } from "./go.mjs";

const baseline = path.join(root, ".data", "social-performance-baseline");
if (!existsSync(baseline)) await cp(path.join(root, "artifacts/staging-source-5533ab4aaf8eec88/api/apps/api"), baseline, { recursive: true, errorOnExist: true, force: false });
await cp(path.join(root, "apps/api/internal/social/read_performance_test.go"), path.join(baseline, "internal/social/read_performance_test.go"));
await mkdir(path.join(root, "artifacts"), { recursive: true });
let pg;
async function run(label, cwd, args) {
  const child = go(args, { cwd, stdio: ["ignore", "pipe", "pipe"], env: { WORLD_TEST_DATABASE_URL: pg.url } });
  let output = "";
  child.stdout.on("data", b => output += b);
  child.stderr.on("data", b => output += b);
  const code = await new Promise((resolve, reject) => { child.on("exit", resolve); child.on("error", reject); });
  await writeFile(path.join(root, `artifacts/v061-social-${label}.log`), output);
  const metric = /SOCIAL_VIEW_METRIC (\{[^\n]+\})/.exec(output);
  return { exit_code: code, metric: metric ? JSON.parse(metric[1]) : null, output };
}
try {
  pg = await localPostgres();
  const before = await run("query-before", baseline, ["test", "-count=1", "-v", "-run", "^TestPostgresSocialViewQueryBudget$", "./internal/social"]);
  if (before.exit_code !== 1 || !before.metric || before.metric.client_operations <= 8) throw Error("Baseline did not reproduce the query amplification");
  const after = await run("query-after", path.join(root, "apps/api"), ["test", "-count=1", "-v", "./internal/social"]);
  if (after.exit_code !== 0 || !after.metric || after.metric.client_operations > 8) {
    console.error(after.output); throw Error("Optimized social integration tests failed");
  }
  const result = { checked_at: new Date().toISOString(), isolated_local_databases: true,
    injected_client_operation_delay_ms: 5, before: before.metric, after: after.metric,
    before_budget_failure_reproduced: true, social_tests_passed: true,
    limitation: "Client-operation tracing with a synthetic delay, not measured production network round trips or a hosted latency claim." };
  await writeFile(path.join(root, "artifacts/v061-social-query-comparison.json"), JSON.stringify(result, null, 2)+"\n");
  console.log(JSON.stringify(result, null, 2));
} finally { if (pg) await pg.stop(); }
