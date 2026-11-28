"use client";
import { useEffect, useState } from "react";
import { gameFetch } from "../lib/api-client";
import { authClient } from "../lib/auth-client";
import { useNusa } from "./nusa-provider";
import { useActionFeedback } from "../lib/use-action-feedback";
import Link from "./localized-link";

type Status = {
  checked_at: string; jobs: { job_type: string; status: string; count: number }[];
  outbox_pending: number; oldest_outbox_seconds: number; due_jobs: number;
  oldest_due_seconds: number; expired_job_leases: number; terminal_failed_jobs: number;
  pool_acquired: number; alerts: string[];
};
export function OperationsPanel() {
  const n = useNusa(), en = n.locale === "en", tr = (id: string, english: string) => en ? english : id;
  const [view, setView] = useState<Status | null>(null), [state, setState] = useState("loading"), [reload, setReload] = useState(0);
  const feedbackRef = useActionFeedback(["login", "denied", "error"].includes(state) ? state : "");
  useEffect(() => {
    let active = true, unsubscribe: (() => void) | undefined;
    void (async () => {
      setState("loading"); setView(null);
      try {
        const response = await gameFetch("/v1/admin/operations", { cache: "no-store" });
        if (!active) return;
        if (!response.ok) { setState(response.status === 401 ? "login" : response.status === 403 ? "denied" : "error"); return; }
        const data = await response.json(); if (active) { setView(data); setState("ready"); }
      } catch { if (active) setState("error"); }
    })();
    const clear = () => { if (active) { setView(null); setReload(value => value + 1); } };
    void authClient().then(client => {
      if (!active || !client) return;
      const listener = client.auth.onAuthStateChange((event) => { if (event !== "INITIAL_SESSION") clear(); });
      unsubscribe = () => listener.data.subscription.unsubscribe();
    }).catch(() => { if (active) { setView(null); setState("error"); } });
    window.addEventListener("nusa:changed", clear);
    return () => { active = false; unsubscribe?.(); window.removeEventListener("nusa:changed", clear); };
  }, [reload]);
  const alerts: Record<string, string> = {
    scheduled_action_lag: tr("Pekerjaan terlambat lebih dari 90 detik", "Jobs are more than 90 seconds overdue"),
    outbox_lag: tr("Event menunggu pengiriman lebih dari 90 detik", "Events have waited more than 90 seconds"),
    expired_job_leases: tr("Ada lease kedaluwarsa yang perlu dipulihkan worker", "Expired leases await worker recovery"),
    terminal_jobs: tr("Ada pekerjaan gagal yang memerlukan pemeriksaan", "Failed jobs require investigation"),
  };
  return <main className="page-content u-account">
    <span className="eyebrow">{tr("OPERASI DUNIA", "WORLD OPERATIONS")}</span>
    <h1>{tr("Kesehatan antrean dan worker", "Queue and worker health")}</h1>
    <p>{tr("Hanya operator dengan izin operasi terpisah yang dapat melihat halaman ini.", "Only operators with a separate operations grant can view this page.")}</p>
    {state === "loading" && <p role="status">{tr("Memeriksa…", "Checking…")}</p>}
    {state === "login" && <p ref={feedbackRef} tabIndex={-1} data-action-feedback role="status" aria-atomic="true">{tr("Masuk dengan akun operator untuk melanjutkan.", "Sign in with an operator account to continue.")} <Link href="/account">{tr("Masuk", "Sign in")}</Link></p>}
    {state === "denied" && <p ref={feedbackRef} tabIndex={-1} data-action-feedback role="status" aria-atomic="true">{tr("Akun ini tidak memiliki izin operasi.", "This account has no operations permission.")}</p>}
    {state === "error" && <p ref={feedbackRef} tabIndex={-1} data-action-feedback role="status" aria-atomic="true">{tr("Status belum dapat diperiksa. Coba kembali.", "Status could not be checked. Try again.")}</p>}
    {view && <section className="u-account-card">
      <p>{tr("Diperiksa", "Checked")}: {new Date(view.checked_at).toLocaleString(en ? "en-US" : "id-ID")}</p>
      {view.alerts.length ? <ul>{view.alerts.map(code => <li key={code}>{alerts[code] || tr("Perlu pemeriksaan operator", "Operator investigation required")}</li>)}</ul> : <p>{tr("Tidak ada peringatan dari indikator antrean ini.", "No alerts from these queue indicators.")}</p>}
      <dl>
        <dt>{tr("Pekerjaan jatuh tempo / keterlambatan tertua", "Due jobs / oldest delay")}</dt><dd>{view.due_jobs} / {view.oldest_due_seconds}s</dd>
        <dt>{tr("Event tertunda / usia tertua", "Pending events / oldest age")}</dt><dd>{view.outbox_pending} / {view.oldest_outbox_seconds}s</dd>
        <dt>{tr("Lease kedaluwarsa / pekerjaan gagal", "Expired leases / failed jobs")}</dt><dd>{view.expired_job_leases} / {view.terminal_failed_jobs}</dd>
        <dt>{tr("Koneksi database aktif", "Acquired database connections")}</dt><dd>{view.pool_acquired}</dd>
      </dl>
      <table><caption>{tr("Ringkasan antrean", "Queue summary")}</caption><thead><tr><th>{tr("Jenis", "Kind")}</th><th>Status</th><th>{tr("Jumlah", "Count")}</th></tr></thead><tbody>{view.jobs.map(job => <tr key={`${job.job_type}:${job.status}`}><td>{job.job_type}</td><td>{job.status}</td><td>{job.count}</td></tr>)}</tbody></table>
    </section>}
    <button className="button secondary" disabled={state === "loading"} onClick={() => setReload(value => value + 1)}>{tr("Periksa kembali", "Check again")}</button>
  </main>;
}
