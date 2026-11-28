import { createHash } from "node:crypto";

export const ORIGIN = "https://nusa-staging.vercel.app";
export const AUTH = "https://hedaedikezigythywwsj.supabase.co";
export const PUBLIC_KEY = "sb_publishable_xxVHzvapc-0rcGwR90eG9g_mloNwjUP";
export const EMAILS = ["a", "b", "c"].map(x => `nusa-e2e-${x}-20261102@example.invalid`);
export const NAMES = ["E2E Farmer 261102", "E2E Neighbor 261102", "E2E Member 261102"];
export const receiptFields = ["id", "actor_id", "character_id", "economic_actor_id", "proposal_id", "status", "ends_at", "finish_at", "wage_minor", "output_quantity", "balance_minor"];
export class E2EError extends Error {
  constructor(code, status = 0) { super(code); this.code = code; this.status = status; }
}
export function validateAccounts(config) {
  if (config?.format !== 1 || config.project_ref !== "hedaedikezigythywwsj" || config.origin !== ORIGIN || config.accounts?.length !== 3) throw new E2EError("wrong_test_configuration");
  config.accounts.forEach((a, i) => {
    if (a.email !== EMAILS[i] || a.display_name !== NAMES[i] || typeof a.password !== "string" || a.password.length < 24) throw new E2EError("dedicated_test_identity_required");
  });
}
export function receipt(data) {
  return Object.fromEntries(receiptFields.filter(k => ["string", "number"].includes(typeof data?.[k])).map(k => [k, data[k]]));
}
export function fingerprint(subject, route, body) {
  return createHash("sha256").update(JSON.stringify([subject, route, body])).digest("hex");
}
export function testPath(route) {
  if (!/^\/v1\/[a-zA-Z0-9/_?=&-]+$/.test(route) || route.includes("..") || /\/(?:admin|auth|link-local)(?:\/|$)/.test(route)) throw new E2EError("test_path_rejected");
  return ORIGIN + route;
}

export class HostedE2EClient {
  constructor({ fetcher = fetch, state, save, apply = false }) {
    this.fetcher = fetcher; this.state = state; this.save = save; this.apply = apply;
    this.players = []; this.requests = 0;
  }
  async request(url, options = {}) {
    const authTargets = ["/auth/v1/token?grant_type=password", "/auth/v1/user", "/auth/v1/logout?scope=local"].map(p => AUTH + p);
    if (!authTargets.includes(url) && (!url.startsWith(ORIGIN + "/v1/") || testPath(url.slice(ORIGIN.length)) !== url)) throw new E2EError("test_destination_rejected");
    if (++this.requests > 100) throw new E2EError("request_budget_reached");
    const timeout = AbortSignal.timeout(25000);
    const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    try { signal.throwIfAborted(); return await this.fetcher(url, { ...options, redirect: "error", cache: "no-store", signal }); }
    catch { throw new E2EError("request_failed_no_automatic_mutation_retry"); }
  }
  async login(config) {
    validateAccounts(config);
    for (const [index, account] of config.accounts.entries()) {
      const res = await this.request(`${AUTH}/auth/v1/token?grant_type=password`, {
        method: "POST", headers: { apikey: PUBLIC_KEY, "Content-Type": "application/json" },
        body: JSON.stringify({ email: account.email, password: account.password }),
      });
      if (!res.ok) throw new E2EError("test_login_failed", res.status);
      const session = await res.json();
      if (typeof session.access_token !== "string") throw new E2EError("test_session_missing");
      // Verify identity with the provider, never trust decoded client JWT claims.
      const verified = await this.request(`${AUTH}/auth/v1/user`, {
        headers: { apikey: PUBLIC_KEY, Authorization: `Bearer ${session.access_token}` },
      });
      if (!verified.ok) throw new E2EError("test_identity_unverified", verified.status);
      const user = await verified.json();
      if (user.email !== EMAILS[index] || !user.email_confirmed_at || !/^[a-f0-9-]{36}$/.test(user.id)) throw new E2EError("dedicated_test_identity_required");
      if (this.players.some(p => p.subject === user.id)) throw new E2EError("three_distinct_identities_required");
      const known = this.state.subjects?.[index];
      if (known && known !== user.id) throw new E2EError("test_identity_changed");
      this.players.push({ subject: user.id, token: session.access_token, name: NAMES[index] });
    }
    this.state.subjects = this.players.map(p => p.subject);
    await this.save();
  }
  async logout() {
    for (const p of this.players) {
      try { await this.request(`${AUTH}/auth/v1/logout?scope=local`, { method: "POST", headers: { apikey: PUBLIC_KEY, Authorization: `Bearer ${p.token}` } }); } catch { /* No global signout; never affect the owner's sessions. */ }
      p.token = "";
    }
  }
  async api(index, route, body, key) {
    const url = testPath(route);
    const headers = { Accept: "application/json", "Accept-Language": "id" };
    if (index !== null) {
      if (!this.players[index]?.token) throw new E2EError("verified_test_session_required");
      headers.Authorization = `Bearer ${this.players[index].token}`;
    }
    if (body !== undefined) {
      if (!this.apply) throw new E2EError("apply_required");
      headers["Content-Type"] = "application/json";
      headers.Origin = ORIGIN;
      headers["Idempotency-Key"] = key;
    }
    const res = await this.request(url, { method: body === undefined ? "GET" : "POST", headers, body: body === undefined ? undefined : JSON.stringify(body) });
    let envelope;
    try { envelope = await res.json(); } catch { throw new E2EError("invalid_api_response", res.status); }
    if (!res.ok) {
      const raw = typeof envelope.error === "string" ? envelope.error : envelope.error?.code;
      throw new E2EError(typeof raw === "string" && /^[a-zA-Z0-9_]{1,80}$/.test(raw) ? raw.toLowerCase() : "game_command_failed", res.status);
    }
    this.state.last_request_id = res.headers.get("x-request-id");
    this.lastTiming = {
      server_timing: res.headers.get("server-timing"),
      invocation_cache: res.headers.get("x-nusa-invocation-cache"),
      vercel_region: res.headers.get("x-vercel-id")?.split("::").slice(0, -1).join("::") ?? null,
    };
    return envelope.data ?? envelope;
  }
  async command(name, index, route, body) {
    if (!this.apply) throw new E2EError("apply_required");
    if (!/^[a-z0-9-]{1,40}$/.test(name) || !this.players[index]) throw new E2EError("invalid_checkpoint_command");
    testPath(route);
    this.state.commands ??= {};
    const hash = fingerprint(this.players[index].subject, route, body);
    const previous = this.state.commands[name];
    if (previous && previous.fingerprint !== hash) throw new E2EError("checkpoint_payload_changed");
    if (previous?.receipt) return previous.receipt;
    const key = `e2e-${this.state.run_id}-${name}`;
    this.state.commands[name] = { fingerprint: hash, key, status: "intent_saved" };
    await this.save(); // Survives a crash after the server commit but before receipt.
    const data = await this.api(index, route, body, key);
    const clean = receipt(data);
    this.state.commands[name] = { fingerprint: hash, key, status: "recorded", receipt: clean };
    await this.save();
    return clean;
  }
  async replay(name, index, route, body) {
    const previous = this.state.commands?.[name];
    if (!previous?.receipt || previous.fingerprint !== fingerprint(this.players[index]?.subject, route, body)) throw new E2EError("replay_checkpoint_required");
    const data = receipt(await this.api(index, route, body, previous.key));
    if (JSON.stringify(data) !== JSON.stringify(previous.receipt)) throw new E2EError("idempotency_receipt_changed");
    return data;
  }
}
