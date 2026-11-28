import { createHash } from "node:crypto";
import { cp, lstat, mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { root } from "./go.mjs";

// Explicit upload allowlist: environment, saves, tooling, build output, logs,
// credentials, and filesystem links never enter either source bundle.
const sources = {
  api: ["apps/api", "deployments/docker/Dockerfile.game", "deployments/cloud-run/cloudbuild.yaml", "deployments/certs/supabase-ca.crt"],
  web: ["apps/web", "package.json", "package-lock.json", ".vercelignore"],
};
const excluded = new Set(["node_modules", ".next", ".git", ".data", ".tools", ".vercel", "artifacts"]);
const sensitive = [
  /-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----/,
  /\bsb_secret_[A-Za-z0-9_-]{20,}\b/,
  /\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,})\b/,
  /\b(?:AKIA|ASIA)[A-Z0-9]{16}\b/,
];
const manifest = { format: 1, created_at: new Date().toISOString(), uploaded: false, bundles: {} };
const files = [];
async function collect(relative, destination) {
  const name = path.basename(relative);
  if (excluded.has(name) || name.startsWith(".env") || /\.(?:dump|backup|pem|p12|pfx|exe|log|tsbuildinfo)$/i.test(name)) return;
  const full = path.join(root, relative);
  const info = await lstat(full);
  if (info.isSymbolicLink()) throw new Error(`Filesystem link refused: ${relative}`);
  if (info.isDirectory()) {
    for (const child of (await readdir(full)).sort()) await collect(path.join(relative, child), destination);
    return;
  }
  if (!info.isFile() || info.size > 4_000_000) throw new Error(`Unexpected source file: ${relative}`);
  const content = await readFile(full);
  for (const pattern of sensitive) if (pattern.test(content.toString("utf8"))) throw new Error(`Possible secret in source: ${relative}`);
  const normalized = relative.replaceAll("\\", "/");
  files.push({ bundle: destination, path: normalized, bytes: content.byteLength, sha256: createHash("sha256").update(content).digest("hex") });
}
for (const [bundle, entries] of Object.entries(sources)) for (const relative of entries) await collect(relative, bundle);
const sourceHash = createHash("sha256").update(JSON.stringify(files)).digest("hex");
const output = path.join(root, "artifacts", `staging-source-${sourceHash.slice(0, 16)}`);
await mkdir(output, { recursive: true });
for (const bundle of Object.keys(sources)) {
  const selected = files.filter(file => file.bundle === bundle);
  for (const file of selected) {
    const target = path.join(output, bundle, file.path);
    await mkdir(path.dirname(target), { recursive: true });
    await cp(path.join(root, file.path), target);
    const copied = await readFile(target);
    if (createHash("sha256").update(copied).digest("hex") !== file.sha256) throw new Error("Source changed while packaging; regenerate before upload");
  }
  manifest.bundles[bundle] = { directory: path.join(output, bundle), files: selected.length, bytes: selected.reduce((sum, file) => sum + file.bytes, 0), entries: selected };
}
manifest.source_sha256 = sourceHash;
await writeFile(path.join(output, "manifest.json"), JSON.stringify(manifest, null, 2) + "\n");
await writeFile(path.join(root, "artifacts", "v06-staging-source-latest.json"), JSON.stringify({ directory: output, source_sha256: sourceHash, uploaded: false }, null, 2) + "\n");
console.log(JSON.stringify({ directory: output, source_sha256: sourceHash, uploaded: false, bundles: Object.fromEntries(Object.entries(manifest.bundles).map(([name, bundle]) => [name, { files: bundle.files, bytes: bundle.bytes }])) }));
