import { execFileSync } from "node:child_process";
import { readFileSync, statSync } from "node:fs";
let files;
try { files = execFileSync("git", ["ls-files", "-z"], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).split("\0").filter(Boolean); }
catch { files = execFileSync("rg", ["--files", "--hidden", "--no-require-git", "-g", "!.git"], { encoding: "utf8" }).trim().split(/\r?\n/); }
const problems = [];
for (const file of files) {
  const normalized = file.replaceAll("\\", "/");
  if (/(^|\/)(\.data|\.tools|\.vercel|artifacts|node_modules|\.next)\//.test(normalized) || /(^|\/)\.env(?:\..*)?$/.test(normalized) && !/\.example$/.test(normalized) || /\.(dump|backup|pem|p12|pfx)$/.test(normalized)) { problems.push(`${file}: private/generated path`); continue; }
  if (statSync(file).size > 4_000_000) continue;
  const source = readFileSync(file, "utf8");
  const rules = [
    ["private key", /-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----/],
    ["GitHub token", /\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,})\b/],
    ["AWS key", /\b(?:AKIA|ASIA)[A-Z0-9]{16}\b/],
    ["Supabase server key", /\bsb_secret_[A-Za-z0-9_-]{20,}\b/],
  ];
  for (const [label, pattern] of rules) if (pattern.test(source)) problems.push(`${file}: possible ${label}`);
}
if (problems.length) { console.error(problems.join("\n")); process.exitCode = 1; }
else console.log(`Source check passed for ${files.length} files (pattern-based, not a full security audit).`);
