"use client";
import Link from "./localized-link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import type { SupabaseClient, User } from "@supabase/supabase-js";
import { useRouter } from "next/navigation";
import { useNusa } from "./nusa-provider";
import { useActionFeedback } from "../lib/use-action-feedback";
import { authClient, authConfig, authRecoveryPending, type AuthConfig } from "../lib/auth-client";
import { gameFetch } from "../lib/api-client";

export function AccountPanel({ register = false }: { register?: boolean }) {
  const router = useRouter();
  const n = useNusa(), en = n.locale === "en", tr = (id: string, english: string) => en ? english : id;
  const [config, setConfig] = useState<AuthConfig | null>(null), [user, setUser] = useState<User | null>(null),
    [character, setCharacter] = useState<Record<string, unknown> | null>(null), [mode, setMode] = useState(register),
    [status, setStatus] = useState(""), [busy, setBusy] = useState(false), [ready, setReady] = useState(false);
  const [characterState, setCharacterState] = useState<"loading" | "ready" | "missing" | "error">("loading"), [retry, setRetry] = useState(0);
  const feedbackRef = useActionFeedback(status);
  const characterFeedbackRef = useActionFeedback(characterState === "error" ? "error" : "");
  const sdk = useRef<SupabaseClient | null>(null), creation = useRef<{ key: string; body: string } | null>(null);
  useEffect(() => {
    let active = true, unsubscribe: (() => void) | undefined;
    void (async () => {
      try {
        const c = await authConfig(), client = await authClient(); if (!active) return;
        setConfig(c); sdk.current = client;
        if (client) {
          const { data } = await client.auth.getSession(); if (!active) return; setUser(data.session?.user ?? null);
          if (authRecoveryPending()) router.replace(`/${n.locale}/account/recovery`);
          const listener = client.auth.onAuthStateChange((_event, session) => {
            if (!active) return; setUser(session?.user ?? null); setCharacter(null); setCharacterState("loading"); setRetry(value => value + 1);
            if (_event === "PASSWORD_RECOVERY") router.replace(`/${n.locale}/account/recovery`);
            window.dispatchEvent(new Event("nusa:changed"));
          }); unsubscribe = () => listener.data.subscription.unsubscribe();
        }
      } catch { if (active) setStatus(tr("Koneksi akun belum tersedia.", "Account connection is unavailable.")); }
      finally { if (active) setReady(true); }
    })();
    return () => { active = false; unsubscribe?.(); };
  }, [n.locale, router]);
  useEffect(() => {
    if (!user) { setCharacter(null); setCharacterState("loading"); return; }
    let active = true;
    setCharacterState("loading"); setCharacter(null);
    void (async () => {
      try {
        const response = await gameFetch("/v1/characters/me", { cache: "no-store" }), value = await response.json();
        if (!active) return;
        if (response.ok) { setCharacter(value); setCharacterState("ready"); }
        else if (response.status === 404 && value.error === "character_not_created") setCharacterState("missing");
        else setCharacterState("error");
      } catch { if (active) setCharacterState("error"); }
    })(); return () => { active = false; };
  }, [user, retry]);
  async function authenticate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!sdk.current || busy) return; setBusy(true); setStatus("");
    const data = new FormData(event.currentTarget), credentials = { email: String(data.get("email")), password: String(data.get("password")) };
    try {
      const result = mode ? await sdk.current.auth.signUp({
        ...credentials,
        options: { emailRedirectTo: `${window.location.origin}/${n.locale}/account` },
      }) : await sdk.current.auth.signInWithPassword(credentials);
      if (result.error) { setStatus(tr("Akun belum dapat digunakan. Periksa email, kata sandi, atau konfirmasi emailmu.", "Unable to sign in. Check your email, password, or email confirmation.")); return; }
      setUser(result.data.session?.user ?? null);
      setStatus(mode && !result.data.session ? tr("Periksa email untuk konfirmasi akun, lalu masuk kembali.", "Check your email to confirm the account, then sign in.") : tr("Berhasil masuk.", "Signed in."));
      await n.refresh();
    } catch { setStatus(tr("Koneksi terputus. Coba kembali.", "Connection lost. Try again.")); } finally { setBusy(false); }
  }
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (busy) return; setBusy(true); setStatus("");
    const form = new FormData(event.currentTarget), body = JSON.stringify({ world_code: "NUSA_ALPHA", display_name: String(form.get("name")), residence_region_code: String(form.get("region")) });
    if (!creation.current || creation.current.body !== body) creation.current = { key: crypto.randomUUID(), body };
    try {
      const response = await gameFetch("/v1/characters", { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": creation.current.key }, body });
      const value = await response.json(); if (!response.ok) { setStatus(value.error === "character_name_unavailable" ? tr("Nama karakter sudah digunakan.", "Character name is already in use.") : tr("Karakter belum berhasil dibuat. Periksa nama dan domisili.", "Could not create the character. Check the name and residence.")); return; }
      creation.current = null; await n.refresh(); const me = await gameFetch("/v1/characters/me"); if (!me.ok) throw Error("character_unconfirmed"); setCharacter(await me.json()); setCharacterState("ready"); setStatus(tr("Karakter tersimpan. Perjalananmu siap dimulai.", "Character saved. Your journey is ready."));
    } catch { setStatus(tr("Hasil belum terkonfirmasi. Kirim kembali tanpa mengubah isian untuk memeriksa hasil yang sama.", "Result unconfirmed. Resubmit the same form to check the same result.")); } finally { setBusy(false); }
  }
  return <main className="page-content u-account">
    <span className="eyebrow">{tr("AKUN DAN PERJALANANMU", "YOUR ACCOUNT AND JOURNEY")}</span>
    <h1>{tr("Satu akun. Ceritamu tetap berlanjut.", "One account. Your story continues.")}</h1>
    {status && <p ref={feedbackRef} tabIndex={-1} data-action-feedback className="e-notice" role="status" aria-atomic="true">{status}</p>}
    {!ready ? <p>{tr("Menghubungkan akun…", "Connecting account…")}</p> : !config?.configured ? <section className="u-account-card">
      <h2>{tr("Masuk dengan akun", "Sign in with an account")}</h2>
      <p>{tr("Login akun belum tersedia di lingkungan ini. Perjalanan lokalmu tetap tersimpan dan dapat dilanjutkan.", "Account sign-in is not available in this environment yet. Your local journey is saved and can continue.")}</p>
      <Link className="button primary" href="/">{tr("Lanjutkan perjalanan lokal", "Continue local journey")}</Link>
    </section> : !user ? <form className="u-account-card" onSubmit={authenticate}>
      <h2>{mode ? tr("Daftar akun", "Create an account") : tr("Masuk", "Sign in")}</h2>
      <label>Email<input name="email" type="email" autoComplete="email" required /></label>
      <label>{tr("Kata sandi", "Password")}<input name="password" type="password" minLength={mode ? 8 : 1} autoComplete={mode ? "new-password" : "current-password"} required /></label>
      <button className="button primary" disabled={busy}>{busy ? tr("Memproses…", "Processing…") : mode ? tr("Daftar", "Register") : tr("Masuk", "Sign in")}</button>
      <button className="e-text-button" type="button" onClick={() => { setMode(!mode); setStatus(""); }}>{mode ? tr("Sudah punya akun? Masuk", "Already have an account? Sign in") : tr("Belum punya akun? Daftar", "Need an account? Register")}</button>
      <Link className="e-text-button" href="/account/forgot-password">{tr("Lupa kata sandi?", "Forgot password?")}</Link>
      <Link className="e-text-button" href="/account/confirm-email">{tr("Kirim ulang email konfirmasi", "Resend confirmation email")}</Link>
    </form> : <>
      {characterState === "loading" ? <p role="status">{tr("Memeriksa karaktermu…", "Checking your character…")}</p> : characterState === "error" ? <section className="u-account-card">
        <p ref={characterFeedbackRef} tabIndex={-1} data-action-feedback role="status" aria-atomic="true">{tr("Karakter belum dapat diperiksa. Coba kembali atau masuk ulang; progresmu tidak dihapus.", "Your character could not be checked. Retry or sign in again; your progress has not been deleted.")}</p>
        <button className="button secondary" disabled={busy} onClick={() => setRetry(value => value + 1)}>{tr("Periksa kembali", "Check again")}</button>
      </section> : character ? <section className="u-account-card"><h2>{String(character.display_name)}</h2><p>{tr("Karakter ini terhubung ke akunmu. Dompet, barang dan progres memakai perjalanan yang sama.", "This character is linked to your account. Wallet, items and progress share the same journey.")}</p><Link className="button primary" href="/">{tr("Masuk ke NUSA", "Enter NUSA")}</Link></section> : <form className="u-account-card" onSubmit={create}>
        <h2>{tr("Mulai karaktermu", "Create your character")}</h2>
        <label>{tr("Nama karakter", "Character name")}<input name="name" minLength={3} maxLength={24} autoComplete="off" required /></label>
        <label>{tr("Domisili awal", "Starting residence")}<select name="region" required>{n.economy?.regions.map(r => <option key={r.id} value={r.code}>{r.name}</option>)}</select></label>
        <p>{tr("Satu karakter per akun di dunia ini. Domisili menentukan lingkungan dan hak partisipasimu.", "One character per account in this world. Residence determines your neighborhood and participation rights.")}</p>
        <button className="button primary" disabled={busy}>{tr("Buat karakter", "Create character")}</button>
        {config.local_onboarding && <button type="button" className="e-text-button" disabled={busy} onClick={async () => {
          setBusy(true); setStatus("");
          try {
            const response = await gameFetch("/v1/characters/link-local", { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": `link-${user.id}` }, body: "{}" });
            if (!response.ok) { setStatus(tr("Karakter lokal tidak tersedia atau sudah terhubung ke akun lain.", "Local character is unavailable or already linked to another account.")); return; }
            await n.refresh(); const me = await gameFetch("/v1/characters/me"); if (!me.ok) throw Error("character_unconfirmed"); setCharacter(await me.json()); setCharacterState("ready"); setStatus(tr("Karakter lokal terhubung. Seluruh progres tetap tersimpan.", "Local character linked. All progress is retained."));
          } catch { setStatus(tr("Hasil belum terkonfirmasi. Coba hubungkan lagi untuk memeriksa hasilnya.", "Result unconfirmed. Retry linking to check the result.")); }
          finally { setBusy(false); }
        }}>{tr("Gunakan karakter lokal di perangkat ini", "Use the local character on this device")}</button>}
      </form>}
      <Link className="e-text-button" href="/account/forgot-password">{tr("Pulihkan kata sandi", "Recover password")}</Link>
      <button className="button secondary" disabled={busy} onClick={async () => {
        if (!sdk.current || busy) return; setBusy(true); setStatus("");
        try {
          const { error } = await sdk.current.auth.signOut({ scope: "local" });
          if (error) throw error;
          setUser(null); setCharacter(null); setCharacterState("loading"); await n.refresh();
        } catch { setStatus(tr("Keluar belum terkonfirmasi. Periksa koneksi dan coba kembali.", "Sign-out is not confirmed. Check the connection and try again.")); }
        finally { setBusy(false); }
      }}>{tr("Keluar dari akun", "Sign out")}</button>
    </>}
  </main>;
}
