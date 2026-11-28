import { localPostgres } from "./postgres.mjs";
import { go } from "./go.mjs";

let pg;
try {
  const url =
    process.env.WORLD_TEST_DATABASE_URL || (pg = await localPostgres()).url;
  console.log(
    "Running PostgreSQL integration tests in isolated nusa_test_* databases.",
  );
  const child = go(
    // Each package creates its own pools; keep packages serial for the local
    // 40-connection cluster. Concurrency tests still run their full goroutines.
    ["test", "-p", "1", "-count=1", "-v", ...process.argv.slice(2), "./internal/world/postgres/...", "./internal/economy/...", "./internal/governance/...", "./internal/social/...", "./internal/life/...", "./internal/platform/runtime/..."],
    { env: { WORLD_TEST_DATABASE_URL: url } },
  );
  process.exitCode = await new Promise((resolve) => {
    child.on("exit", (code) => resolve(code ?? 1));
    child.on("error", () => resolve(1));
  });
} finally {
  if (pg) await pg.stop();
}
