import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { loadEnvFile } from "node:process";
import path from "node:path";
import { go, root } from "./go.mjs";
import { localPostgres } from "./postgres.mjs";

// Local configuration is shared by the Go backend and Next.js. Explicit process
// environment values take precedence; this ignored file is optional.
const localEnv = path.join(root, ".env.local");
if (existsSync(localEnv)) loadEnvFile(localEnv);

if (process.env.NUSA_MODE === "production")
  throw new Error(
    "Use the compiled foundation server and Next.js start for deployment. This launcher is for local development/preview.",
  );
const external = process.env.WORLD_DATABASE_URL || process.env.DATABASE_URL;
const database = external
  ? { url: external, async stop() {} }
  : await localPostgres();
const children = [];
let stopping = false;
async function stop(code = 0) {
  if (stopping) return;
  stopping = true;
  for (const child of children)
    if (child.exitCode === null && !child.killed) child.kill();
  try {
    await database.stop();
  } catch {
    console.error(
      "Could not stop the owned PostgreSQL cluster; use npm run db:stop.",
    );
  }
  process.exitCode = code;
}
process.on("SIGINT", () => void stop());
process.on("SIGTERM", () => void stop());
try {
  for (const target of ["foundation"]) {
    const binary = path.join(
      root,
      ".tools",
      `nusa-${target}${process.platform === "win32" ? ".exe" : ""}`,
    );
    const build = go(["build", "-o", binary, `./cmd/${target}`]);
    const code = await new Promise((resolve) => {
      build.on("exit", resolve);
      build.on("error", () => resolve(1));
    });
    if (code !== 0) throw new Error(`Build failed: ${target}`);
    if (stopping) throw new Error("Launch interrupted");
    const env = { ...process.env, WORLD_DATABASE_URL: database.url };
    const child = spawn(binary, [], {
      cwd: path.join(root, "apps", "api"),
      stdio: "inherit",
      windowsHide: true,
      env,
    });
    children.push(child);
    child.on("exit", (code) => void stop(code ?? 1));
    child.on("error", () => void stop(1));
  }
  const web = spawn(
    process.execPath,
    [
      path.join(root, "node_modules", "next", "dist", "bin", "next"),
      process.argv.includes("--production") ? "start" : "dev",
      "--hostname",
      "127.0.0.1",
    ],
    {
      cwd: path.join(root, "apps", "web"),
      stdio: "inherit",
      windowsHide: true,
      env: process.env,
    },
  );
  children.push(web);
  web.on("exit", (code) => void stop(code ?? 1));
  web.on("error", () => void stop(1));
} catch (error) {
  console.error(error.message);
  await stop(1);
}
