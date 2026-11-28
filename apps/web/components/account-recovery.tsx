"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import type { SupabaseClient } from "@supabase/supabase-js";
import Link from "./localized-link";
import { CircleCheck } from "lucide-react";
import { useNusa } from "./nusa-provider";
import { useActionFeedback } from "../lib/use-action-feedback";
import { authClient, authConfig, clearAuthRecovery } from "../lib/auth-client";
import { checkRecoveryEmail, completePasswordRecovery, requestAccountEmail, signOutRecoveredSession, type AccountActionCode } from "../lib/auth-actions";

export function AccountRecovery({ update = false, confirmation = false }: { update?: boolean; confirmation?: boolean }) {
  const n = useNusa(), en = n.locale === "en", tr = (id: string, english: string) => en ? english : id;
  const sdk = useRef<SupabaseClient | null>(null);
  const registrationCheck = useRef<typeof checkRecoveryEmail>(checkRecoveryEmail);
  const [ready, setReady] = useState(false), [available, setAvailable] = useState(false), [hasSession, setHasSession] = useState(false);
  const [busy, setBusy] = useState(false), [cooldown, setCooldown] = useState(false), [result, setResult] = useState<AccountActionCode | null>(null);
  const [feedbackRevision, setFeedbackRevision] = useState(0);
  const feedbackRef = useActionFeedback(result, feedbackRevision);
  const changed = result === "password_changed" || result === "password_changed_signout_failed";
  useEffect(() => {
    let active = true, unsubscribe: (() => void) | undefined;
    void (async () => {
      try {
        const client = await authClient(); if (!active) return;
        const config = await authConfig(); if (!active) return;
        // Only the hosted database contains canonical Supabase Auth users.
        // Local development retains the provider's neutral recovery response.
        registrationCheck.current = config.local_onboarding ? async () => "registered" : checkRecoveryEmail;
        sdk.current = client; setAvailable(!!client);
        if (client) {
          const listener = client.auth.onAuthStateChange((_event, session) => {
            if (active) setHasSession(!!session?.user);
          });
          unsubscribe = () => listener.data.subscription.unsubscribe();
          const { data, error } = await client.auth.getSession();
          if (active) setHasSession(!error && !!data.session?.user);
        }
      } catch { if (active) setAvailable(false); }
      finally { if (active) setReady(true); }
    })();
    return () => { active = false; unsubscribe?.(); };
  }, []);
  useEffect(() => {
    if (!cooldown) return;
    const timer = window.setTimeout(() => setCooldown(false), 60_000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);
  const messages: Record<AccountActionCode, string> = {
    email_requested: tr("Jika alamat ini memenuhi syarat, email akan dikirim. Periksa kotak masuk dan spam.", "If this address is eligible, an email will be sent. Check your inbox and spam folder."),
    email_invalid: tr("Masukkan alamat email yang valid.", "Enter a valid email address."),
    email_not_registered: tr("Email ini belum terdaftar di NUSA. Periksa alamat emailmu atau buat akun terlebih dahulu.", "This email is not registered with NUSA. Check the address or create an account first."),
    rate_limited: tr("Terlalu banyak permintaan. Tunggu sebelum mencoba kembali.", "Too many requests. Wait before trying again."),
    request_failed: tr("Permintaan belum berhasil. Coba lagi nanti atau hubungi pengelola NUSA.", "The request could not be completed. Try later or contact NUSA support."),
    password_mismatch: tr("Kedua kata sandi harus sama.", "The passwords must match."),
    password_short: tr("Gunakan kata sandi sepanjang 8–128 karakter.", "Use a password between 8 and 128 characters."),
    session_required: tr("Tautan tidak valid atau sudah kedaluwarsa. Minta tautan pemulihan baru.", "The link is invalid or has expired. Request a new recovery link."),
    password_update_failed: tr("Kata sandi belum berhasil diperbarui. Periksa tautan dan gunakan kata sandi baru yang kuat.", "The password could not be updated. Check the link and choose a strong new password."),
    password_changed: tr("Kata sandi diperbarui. Silakan masuk kembali.", "Password updated. Please sign in again."),
    password_changed_signout_failed: tr("Kata sandi diperbarui, tetapi keluar dari sesi belum terkonfirmasi. Coba keluar kembali.", "Password updated, but signing out is not confirmed. Retry signing out."),
  };
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!sdk.current || busy || (!update && cooldown)) return;
    const form = event.currentTarget, data = new FormData(form);
    setBusy(true); setResult(null);
    try {
      const outcome = update
        ? await completePasswordRecovery(sdk.current.auth, String(data.get("password") || ""), String(data.get("confirm") || ""))
        : await requestAccountEmail(sdk.current.auth, String(data.get("email") || ""), `${window.location.origin}/${n.locale}/account`, confirmation, registrationCheck.current);
      setResult(outcome.code);
      setFeedbackRevision(value => value + 1);
      if (!update && (outcome.ok || outcome.code === "rate_limited")) setCooldown(true);
      if (outcome.code === "session_required") setHasSession(false);
      if (outcome.code === "password_changed" || outcome.code === "password_changed_signout_failed") {
        clearAuthRecovery();
        form.reset(); window.dispatchEvent(new Event("nusa:changed")); await n.refresh();
      }
    } finally { setBusy(false); }
  }
  return <main className="page-content u-account">
    <span className="eyebrow">{tr("AKUN DAN PERJALANANMU", "YOUR ACCOUNT AND JOURNEY")}</span>
    <h1>{changed ? tr("Kata sandi berhasil diperbarui", "Password updated successfully") : update ? tr("Atur kata sandi baru", "Set a new password") : confirmation ? tr("Konfirmasi alamat email", "Confirm your email address") : tr("Pulihkan akses akunmu", "Recover your account")}</h1>
    {result && !changed && <p ref={feedbackRef} tabIndex={-1} data-action-feedback className="e-notice" role="status" aria-live="polite" aria-atomic="true">{messages[result]}</p>}
    {!ready ? <p>{tr("Menghubungkan akun…", "Connecting account…")}</p> : !available ? <section className="u-account-card"><p>{tr("Layanan akun belum tersedia. Coba kembali nanti.", "Account service is unavailable. Try again later.")}</p></section> : changed ? <section className="u-account-card">
      <div ref={feedbackRef} tabIndex={-1} data-action-feedback className="u-account-success" role="status" aria-live="polite" aria-atomic="true">
        <CircleCheck size={40} aria-hidden="true" />
        <h2>{tr("Berhasil!", "Success!")}</h2>
        <p>{messages[result!]}</p>
      </div>
      {result === "password_changed_signout_failed" && <button className="button primary" disabled={busy} onClick={async () => {
        if (!sdk.current || busy) return; setBusy(true);
        try { const outcome = await signOutRecoveredSession(sdk.current.auth); setResult(outcome.code); setFeedbackRevision(value => value + 1); window.dispatchEvent(new Event("nusa:changed")); await n.refresh(); }
        finally { setBusy(false); }
      }}>{tr("Keluar dari sesi", "Sign out of sessions")}</button>}
      <Link className="button primary" href="/account">{tr("Masuk dengan kata sandi baru", "Sign in with your new password")}</Link>
    </section> : update && !hasSession && !busy ? <section className="u-account-card">
      <p>{tr("Buka tautan pemulihan terbaru dari emailmu untuk melanjutkan.", "Open the latest recovery link from your email to continue.")}</p>
      <Link className="button primary" href="/account/forgot-password">{tr("Minta tautan baru", "Request a new link")}</Link>
    </section> : <form className="u-account-card" onSubmit={submit}>
      <h2>{update ? tr("Kata sandi baru", "New password") : confirmation ? tr("Kirim ulang konfirmasi", "Resend confirmation") : tr("Kirim tautan pemulihan", "Send a recovery link")}</h2>
      {update ? <>
        <label>{tr("Kata sandi baru", "New password")}<input name="password" type="password" minLength={8} maxLength={128} autoComplete="new-password" required disabled={busy} /></label>
        <label>{tr("Ulangi kata sandi", "Confirm password")}<input name="confirm" type="password" minLength={8} maxLength={128} autoComplete="new-password" required disabled={busy} /></label>
      </> : <>
        <p>{confirmation ? tr("Gunakan alamat email yang dipakai saat mendaftar.", "Use the email address you registered with.") : tr("Masukkan alamat email akunmu. Kami akan mengirim petunjuk untuk mengatur kata sandi baru.", "Enter your account email. We will send instructions to set a new password.")}</p>
        <label>Email<input name="email" type="email" autoComplete="email" required disabled={busy} /></label>
      </>}
      <button className="button primary" disabled={busy || (!update && cooldown)}>{busy ? tr("Memproses…", "Processing…") : cooldown ? tr("Tunggu 1 menit sebelum mengirim ulang", "Wait 1 minute before resending") : update ? tr("Simpan kata sandi", "Save password") : tr("Kirim email", "Send email")}</button>
    </form>}
    {!changed && <Link className="e-text-button" href="/account" onClick={clearAuthRecovery}>{tr("Kembali ke akun", "Back to account")}</Link>}
  </main>;
}
