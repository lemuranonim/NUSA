import { spawn } from "node:child_process";
import { existsSync, mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

export const root = fileURLToPath(new URL("../", import.meta.url));
export function go(args, options = {}) {
  const portable = path.join(
    root,
    ".tools",
    "go",
    "bin",
    process.platform === "win32" ? "go.exe" : "go",
  );
  const cache = path.join(root, ".tools", "gocache");
  const temp = path.join(root, ".tools", "tmp");
  mkdirSync(cache, { recursive: true });
  mkdirSync(temp, { recursive: true });
  return spawn(existsSync(portable) ? portable : "go", args, {
    cwd: path.join(root, "apps", "api"),
    stdio: "inherit",
    ...options,
    env: {
      ...process.env,
      GOPATH: path.join(root, ".tools", "gopath"),
      GOCACHE: cache,
      GOTMPDIR: temp,
      TMP: temp,
      TEMP: temp,
      ...options.env,
    },
  });
}
if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  go(process.argv.slice(2)).on("exit", (code) => process.exit(code ?? 1));
}
