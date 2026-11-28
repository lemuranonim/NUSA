import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { randomBytes } from "node:crypto";
import { existsSync } from "node:fs";
import { mkdir, readFile, writeFile, unlink } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { root } from "./go.mjs";

const exec = promisify(execFile);
const directory = path.join(root, ".data", "foundation-postgres");
const cluster = path.join(directory, "cluster");
const configFile = path.join(directory, "connection.json");
function binary(name) {
  const bin =
    process.env.NUSA_PG_BIN ||
    (process.platform === "win32" ? "C:/Program Files/PostgreSQL/18/bin" : "");
  return bin
    ? path.join(bin, name + (process.platform === "win32" ? ".exe" : ""))
    : name;
}
async function run(name, args, env = {}) {
  try {
    return await exec(binary(name), args, {
      windowsHide: true,
      env: { ...process.env, ...env },
      timeout: 60000,
    });
  } catch (error) {
    throw new Error(`${name} failed: ${error.stderr || error.message}`);
  }
}
export async function localPostgres() {
  await mkdir(directory, { recursive: true });
  let config;
  if (existsSync(configFile))
    config = JSON.parse(await readFile(configFile, "utf8"));
  else {
    config = {
      user: "nusa_dev",
      password: randomBytes(32).toString("hex"),
      port: Number(process.env.NUSA_PG_PORT || 55432),
    };
    await writeFile(configFile, JSON.stringify(config), { mode: 0o600 });
  }
  if (
    !Number.isInteger(config.port) ||
    config.port < 1024 ||
    config.port > 65535
  )
    throw new Error("Invalid development PostgreSQL port");
  if (!existsSync(path.join(cluster, "PG_VERSION"))) {
    const passwordFile = path.join(directory, "init-password.tmp");
    await writeFile(passwordFile, config.password, { mode: 0o600 });
    try {
      await run("initdb", [
        "-D",
        cluster,
        "-U",
        config.user,
        "--auth=scram-sha-256",
        "--pwfile",
        passwordFile,
        "--encoding=UTF8",
        "--locale=C",
      ]);
    } finally {
      await unlink(passwordFile).catch(() => {});
    }
  }
  let started = false;
  try {
    await run("pg_ctl", ["-D", cluster, "status"]);
  } catch {
    await run("pg_ctl", [
      "-D",
      cluster,
      "-l",
      path.join(directory, "postgres.log"),
      "-o",
      `-h 127.0.0.1 -p ${config.port} -c max_connections=40`,
      "-w",
      "start",
    ]);
    started = true;
  }
  const env = { PGPASSWORD: config.password };
  const args = [
    "-h",
    "127.0.0.1",
    "-p",
    String(config.port),
    "-U",
    config.user,
  ];
  const result = await run(
    "psql",
    [
      ...args,
      "-d",
      "postgres",
      "-Atc",
      "SELECT 1 FROM pg_database WHERE datname='nusa_world'",
    ],
    env,
  );
  if (result.stdout.trim() !== "1")
    await run("createdb", [...args, "nusa_world"], env);
  const url = `postgresql://${config.user}:${encodeURIComponent(config.password)}@127.0.0.1:${config.port}/nusa_world?sslmode=disable`;
  return {
    url,
    started,
    port: config.port,
    async stop() {
      if (started) {
        await run("pg_ctl", ["-D", cluster, "-m", "fast", "-w", "stop"]);
        started = false;
      }
    },
  };
}
if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  if (process.argv[2] === "stop") {
    await run("pg_ctl", ["-D", cluster, "-m", "fast", "-w", "stop"]);
    console.log("Project PostgreSQL stopped.");
  } else {
    const pg = await localPostgres();
    console.log(
      `Project PostgreSQL ready on 127.0.0.1:${pg.port}. Connection settings remain in .data/.`,
    );
  }
}
