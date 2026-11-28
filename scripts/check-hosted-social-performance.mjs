import { readFile, writeFile } from "node:fs/promises";
import { HostedE2EClient, E2EError, ORIGIN } from "./hosted-e2e-client.mjs";

const label = process.argv[2];
if (!["before", "after"].includes(label)) throw Error("Use before or after");
const root = new URL("../", import.meta.url);
const report = { checked_at: new Date().toISOString(), label, origin: ORIGIN,
  game_mutations: 0, passed: true, samples: [], summary: {} };
let client;
try {
  const state = JSON.parse(await readFile(new URL(".data/staging-e2e/checkpoint.json", root), "utf8"));
  const config = JSON.parse(await readFile(new URL(".data/staging-e2e/accounts.json", root), "utf8"));
  client = new HostedE2EClient({ state, save: async () => {}, apply: false });
  await client.login(config);
  for (let round = 0; round < 2; round++) for (let actor = 0; actor < 3; actor++) {
    for (const route of ["/v1/economy", "/v1/life", "/v1/social"]) {
      const start = performance.now();
      await client.api(actor, route);
      report.samples.push({ round, test_player: actor, route,
        elapsed_ms: Math.round(performance.now() - start), ...client.lastTiming });
    }
  }
} catch (error) {
  report.passed = false;
  report.error = error instanceof E2EError ? error.code : "read_only_probe_failed";
} finally { if (client) await client.logout(); }
for (const route of ["/v1/economy", "/v1/life", "/v1/social"]) {
  const values = report.samples.filter(s => s.route === route).map(s => s.elapsed_ms).sort((a,b) => a-b);
  if (values.length) report.summary[route] = { count: values.length, min_ms: values[0],
    median_ms: values[Math.floor(values.length / 2)], p95_ms: values[Math.ceil(values.length * .95) - 1], max_ms: values.at(-1) };
}
report.limitation = "Read-only samples on three existing test identities; not a live follow/friend command benchmark or representative load test.";
const name = `v061-social-read-${label}-${report.checked_at.replaceAll(/[:.]/g,"-")}.json`;
await writeFile(new URL(`artifacts/${name}`,root), JSON.stringify(report,null,2)+"\n");
console.log(JSON.stringify({ ...report, samples: undefined, artifact: name }, null, 2));
if (!report.passed) process.exitCode = 1;
