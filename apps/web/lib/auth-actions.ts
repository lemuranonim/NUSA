import type { SupabaseClient } from "@supabase/supabase-js";

type Auth = Pick<SupabaseClient["auth"], "getUser" | "updateUser" | "signOut" | "resetPasswordForEmail" | "resend">;
export type AccountActionCode = "email_requested" | "email_invalid" | "email_not_registered" | "rate_limited" | "request_failed" |
  "password_mismatch" | "password_short" | "session_required" | "password_update_failed" |
  "password_changed" | "password_changed_signout_failed";
export type AccountActionResult = { ok: boolean; code: AccountActionCode };

type RecoveryCheck = "registered" | "email_not_registered" | "rate_limited" | "request_failed";
type RecoveryEmailChecker = (email: string) => Promise<RecoveryCheck>;

// The explicit registration check is server-side and rate limited. Never infer
// account existence from a neutral Supabase recovery response or provider text.
export async function checkRecoveryEmail(email: string, fetcher: typeof fetch = fetch): Promise<RecoveryCheck> {
  try {
    const response = await fetcher("/v1/auth/recovery-check", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email }), cache: "no-store", signal: AbortSignal.timeout(10_000),
    });
    if (response.status === 429) return "rate_limited";
    const body = await response.json();
    if (response.ok && body.data?.registered === true) return "registered";
    if (response.status === 404 && body.error?.code === "ACCOUNT_NOT_REGISTERED") return "email_not_registered";
    return "request_failed";
  } catch { return "request_failed"; }
}

export async function requestAccountEmail(auth: Auth, email: string, redirectTo: string, confirmation = false, checkRegistration: RecoveryEmailChecker = checkRecoveryEmail): Promise<AccountActionResult> {
  const address = email.trim().toLowerCase();
  if (address.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(address)) return { ok: false, code: "email_invalid" };
  try {
    if (!confirmation) {
      const checked = await checkRegistration(address);
      if (checked !== "registered") return { ok: false, code: checked };
    }
    const { error } = confirmation
      ? await auth.resend({ type: "signup", email: address, options: { emailRedirectTo: redirectTo } })
      : await auth.resetPasswordForEmail(address, { redirectTo });
    if (error) return { ok: false, code: error.status === 429 ? "rate_limited" : "request_failed" };
    return { ok: true, code: "email_requested" };
  } catch { return { ok: false, code: "request_failed" }; }
}

export async function signOutRecoveredSession(auth: Auth): Promise<AccountActionResult> {
  try {
    const { error } = await auth.signOut({ scope: "global" });
    return error ? { ok: false, code: "password_changed_signout_failed" } : { ok: true, code: "password_changed" };
  } catch { return { ok: false, code: "password_changed_signout_failed" }; }
}

export async function completePasswordRecovery(auth: Auth, password: string, confirmation: string): Promise<AccountActionResult> {
  if (password.length < 8 || password.length > 128) return { ok: false, code: "password_short" };
  if (password !== confirmation) return { ok: false, code: "password_mismatch" };
  try {
    // A URL or a locally cached session is not proof that a recovery link is valid.
    // The provider must verify the current user before a credential mutation.
    const { data, error } = await auth.getUser();
    if (error || !data.user) return { ok: false, code: "session_required" };
    const result = await auth.updateUser({ password });
    if (result.error) return { ok: false, code: "password_update_failed" };
  } catch { return { ok: false, code: "password_update_failed" }; }
  return signOutRecoveredSession(auth);
}
