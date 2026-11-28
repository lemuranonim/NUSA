import { createHash } from "node:crypto";

type Environment = Record<string, string | undefined>;
type Credential = { token: string; cache: "miss" | "hit" | "shared" | "uncached"; invalidate: () => void };
type InvocationProvider = (config: ReturnType<typeof configuration>, signal: AbortSignal) => Promise<Credential>;
type Dependencies = { fetch: typeof fetch; oidcToken: () => Promise<string>; invocation?: InvocationProvider };

function unavailable(code = "BACKEND_UNAVAILABLE", status = 503) {
  return Response.json({ error: { code, message: "Layanan belum tersedia. Coba lagi sebentar." } }, {
    status, headers: { "Cache-Control": "private, no-store" },
  });
}

function configuration(env: Environment) {
  const hosted = env.VERCEL === "1";
  const mode = env.NUSA_BACKEND_AUTH_MODE || (hosted ? "google-oidc" : "local");
  const backend = new URL(env.NUSA_WORLD_API_URL || (hosted ? "" : "http://127.0.0.1:8081"));
  if (backend.username || backend.password || backend.pathname !== "/" || backend.search || backend.hash) throw new Error("backend_origin_required");
  if (mode === "local") {
    if (hosted || backend.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(backend.hostname)) throw new Error("local_backend_required");
    return { backend, mode };
  }
  if (mode !== "google-oidc" || backend.protocol !== "https:" || !backend.hostname.endsWith(".run.app") || backend.port) throw new Error("private_cloud_run_required");
  const audience = env.NUSA_GCP_WIF_AUDIENCE || "";
  const account = env.NUSA_GCP_INVOKER_SERVICE_ACCOUNT || "";
  if (!/^\/\/iam\.googleapis\.com\/projects\/\d+\/locations\/global\/workloadIdentityPools\/[a-z0-9-]+\/providers\/[a-z0-9-]+$/.test(audience)) throw new Error("wif_provider_required");
  if (!/^[a-z0-9-]+@[a-z0-9-]+\.iam\.gserviceaccount\.com$/.test(account)) throw new Error("invoker_required");
  return { backend, mode, audience, account };
}

async function invocationToken(config: ReturnType<typeof configuration>, deps: Dependencies, signal: AbortSignal, subjectToken: string) {
  if (!subjectToken) throw new Error("oidc_required");
  const exchange = await deps.fetch("https://sts.googleapis.com/v1/token", {
    method: "POST", redirect: "error", cache: "no-store", signal,
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      audience: config.audience!, grant_type: "urn:ietf:params:oauth:grant-type:token-exchange",
      requested_token_type: "urn:ietf:params:oauth:token-type:access_token",
      scope: "https://www.googleapis.com/auth/cloud-platform",
      subject_token_type: "urn:ietf:params:oauth:token-type:jwt", subject_token: subjectToken,
    }),
  });
  if (!exchange.ok) throw new Error("exchange_failed");
  const access: { access_token?: string; token_type?: string } = await exchange.json();
  if (!access.access_token || access.token_type?.toLowerCase() !== "bearer") throw new Error("exchange_failed");
  const identity = await deps.fetch(`https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/${config.account}:generateIdToken`, {
    method: "POST", redirect: "error", cache: "no-store", signal,
    headers: { "Content-Type": "application/json", Authorization: `Bearer ${access.access_token}` },
    body: JSON.stringify({ audience: config.backend.origin, includeEmail: true }),
  });
  if (!identity.ok) throw new Error("identity_failed");
  const result: { token?: string } = await identity.json();
  if (!result.token) throw new Error("identity_failed");
  return result.token;
}

// Claims only bound reuse time; they never establish identity. STS and Cloud Run
// still verify credentials. Cache keys include the exact workload token hash.
function expiry(token: string) {
  try {
    const parts = token.split(".");
    if (parts.length !== 3) return 0;
    const value = JSON.parse(Buffer.from(parts[1], "base64url").toString("utf8"));
    return Number.isSafeInteger(value.exp) ? value.exp * 1000 : 0;
  } catch { return 0; }
}

function waitForCredential<T>(pending: Promise<T>, signal: AbortSignal): Promise<T> {
  if (signal.aborted) return Promise.reject(signal.reason);
  return new Promise((resolve, reject) => {
    const abort = () => reject(signal.reason);
    signal.addEventListener("abort", abort, { once: true });
    pending.then(value => { signal.removeEventListener("abort", abort); resolve(value); }, error => {
      signal.removeEventListener("abort", abort); reject(error);
    });
  });
}

// Per-process only: at most eight entries, two-minute maximum reuse, sixty-second
// expiry margin. Never stores a player's JWT, response, STS access token or data.
// A cancelled caller cannot abort another caller's shared credential exchange.
export function createInvocationProvider(deps: Dependencies, now: () => number = Date.now): InvocationProvider {
  type Entry = { pending: Promise<{ token: string; expires: number }>; expires: number; token?: string };
  const entries = new Map<string, Entry>();
  return async (config, signal) => {
    signal.throwIfAborted();
    const subject = await deps.oidcToken();
    if (!subject || subject.length > 16_384) throw new Error("oidc_required");
    signal.throwIfAborted();
    for (const [key, value] of entries) if (value.expires <= now()) entries.delete(key);
    const key = JSON.stringify([config.backend.origin, config.audience, config.account, createHash("sha256").update(subject).digest("hex")]);
    let entry = entries.get(key);
    let cache: Credential["cache"] = entry ? (entry.token ? "hit" : "shared") : "miss";
    if (!entry) {
      if (entries.size >= 8) throw new Error("invocation_capacity");
      const next: Entry = { expires: now() + 12_000, pending: Promise.resolve({ token: "", expires: 0 }) };
      next.pending = invocationToken(config, deps, AbortSignal.timeout(12_000), subject).then(token => {
        const expires = Math.min(now() + 120_000, expiry(subject) - 60_000, expiry(token) - 60_000);
        next.token = token; next.expires = expires;
        if (expires <= now() && entries.get(key) === next) entries.delete(key);
        return { token, expires };
      }, error => { if (entries.get(key) === next) entries.delete(key); throw error; });
      entries.set(key, next); entry = next;
    }
    const value = await waitForCredential(entry.pending, signal);
    if (value.expires <= now()) cache = "uncached";
    const selected = entry;
    return { token: value.token, cache, invalidate: () => { if (entries.get(key) === selected) entries.delete(key); } };
  };
}

// Fixed server-configured destination. No user-controlled host, IAM token,
// forwarded identity, cookies (hosted), redirects, or response caching.
export async function proxyBackend(request: Request, env: Environment, deps: Dependencies): Promise<Response> {
  const start = performance.now();
  const path = new URL(request.url);
  if (!path.pathname.startsWith("/v1/") || /%2f|%5c|%2e/i.test(path.pathname)) return unavailable("INVALID_API_PATH", 400);
  let config: ReturnType<typeof configuration>;
  try { config = configuration(env); } catch { return unavailable("BACKEND_NOT_CONFIGURED"); }
  const headers = new Headers();
  for (const name of ["authorization", "content-type", "accept", "origin", "idempotency-key", "x-csrf-token", "accept-language"]) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  if (config.mode === "local") {
    const cookie = request.headers.get("cookie");
    if (cookie) headers.set("cookie", cookie);
  }
  const signal = AbortSignal.any([request.signal, AbortSignal.timeout(25_000)]);
  try {
    let body: Uint8Array | undefined;
    if (!["GET", "HEAD"].includes(request.method) && request.body) {
      const reader = request.body.getReader();
      const chunks: Uint8Array[] = [];
      let size = 0;
      while (true) {
        const chunk = await reader.read();
        if (chunk.done) break;
        size += chunk.value.byteLength;
        if (size > 16_384) {
          void reader.cancel().catch(() => {});
          return unavailable("REQUEST_TOO_LARGE", 413);
        }
        chunks.push(chunk.value);
      }
      body = new Uint8Array(size);
      let offset = 0;
      for (const chunk of chunks) { body.set(chunk, offset); offset += chunk.byteLength; }
    }
    const authStart = performance.now();
    let credential: Credential | undefined;
    if (config.mode === "google-oidc") {
      credential = deps.invocation ? await deps.invocation(config, signal) : {
        token: await invocationToken(config, deps, signal, await deps.oidcToken()), cache: "uncached", invalidate: () => {},
      };
      headers.set("X-Serverless-Authorization", `Bearer ${credential.token}`);
    }
    const authMs = performance.now() - authStart;
    const upstreamStart = performance.now();
    const response = await deps.fetch(`${config.backend.origin}${path.pathname}${path.search}`, {
      method: request.method, headers, redirect: "manual", cache: "no-store", signal,
      body: body as BodyInit | undefined,
    });
    const upstreamMs = performance.now() - upstreamStart;
    // Invalidate on a denial and return it unchanged. Never retry a command.
    if (response.status === 401 || response.status === 403) credential?.invalidate();
    if (response.status >= 300 && response.status < 400) return unavailable("BACKEND_REDIRECT_REJECTED", 502);
    const outgoing = new Headers({ "Cache-Control": "private, no-store" });
    outgoing.set("Server-Timing", `invocation;dur=${authMs.toFixed(1)}, upstream;dur=${upstreamMs.toFixed(1)}, proxy;dur=${(performance.now() - start).toFixed(1)}`);
    if (credential) outgoing.set("X-Nusa-Invocation-Cache", credential.cache);
    for (const name of ["content-type", "retry-after", "x-request-id"]) {
      const value = response.headers.get(name);
      if (value) outgoing.set(name, value);
    }
    if (config.mode === "local") for (const cookie of response.headers.getSetCookie()) outgoing.append("set-cookie", cookie);
    return new Response(request.method === "HEAD" ? null : response.body, { status: response.status, headers: outgoing });
  } catch {
    // Provider errors can contain tokens or connection metadata. Never echo/log.
    return unavailable();
  }
}
