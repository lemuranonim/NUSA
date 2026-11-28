"use client";
import { createClient, type SupabaseClient } from "@supabase/supabase-js";
export type AuthConfig = { configured: boolean; url: string; publishable_key: string; local_onboarding: boolean; realtime_enabled?: boolean };
let config: Promise<AuthConfig> | undefined;
let client: Promise<SupabaseClient | null> | undefined;
let recoveryPending = false;
export function authRecoveryPending() { return recoveryPending; }
export function clearAuthRecovery() { recoveryPending = false; }
export function authConfig() {
  return config ??= fetch("/v1/auth/config", { cache: "no-store" }).then(async r => {
    if (r.status === 404) return { configured: false, url: "", publishable_key: "", local_onboarding: true };
    if (!r.ok) throw Error("auth_unavailable");
    const body = await r.json(); return (body.data ?? body) as AuthConfig;
  }).catch(error => { config = undefined; throw error; });
}
export function authClient() {
  return client ??= authConfig().then(c => {
    if (!c.configured) return null;
    const sdk = createClient(c.url, c.publishable_key, {
      auth: { persistSession: true, autoRefreshToken: true, detectSessionInUrl: true },
    });
    // Capture recovery before any page/provider waits for initial session loading.
    // Keep the already-allowlisted /account callback; tokens stay inside the SDK.
    sdk.auth.onAuthStateChange(event => {
      if (event === "PASSWORD_RECOVERY") recoveryPending = true;
      else if (event === "SIGNED_OUT") recoveryPending = false;
    });
    return sdk;
  }).catch(error => { client = undefined; throw error; });
}
