"use client";
import { gameFetch } from "../lib/api-client";
import Link from "./localized-link";
import { usePageAnchor } from "../lib/use-page-anchor";
import { useActionFeedback } from "../lib/use-action-feedback";
import { useNusa, notifyWorldChange } from "./nusa-provider";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronRight,
  Clock3,
  Compass,
  FileText,
  Globe2,
  Landmark,
  Leaf,
  LoaderCircle,
  MessageSquare,
  RefreshCw,
  Scale,
  ShieldCheck,
  Sprout,
  Store,
  Users,
  Vote,
  Wallet,
} from "lucide-react";
import type { GovView } from "../lib/governance-types";

const labels: Record<string, [string, string]> = {
  KADES: ["Kepala desa", "Village chief"],
  BPD: ["Badan Permusyawaratan Desa", "Village council"],
  TREASURER: ["Bendahara", "Treasurer"],
  LURAH: ["Lurah", "Urban administrator"],
  CAMAT: ["Camat", "District administrator"],
  REGENT: ["Pengawas kabupaten", "Regency inspector"],
  ROAD_UPGRADE: ["Perbaikan jalan", "Road upgrade"],
  IRRIGATION: ["Irigasi desa", "Village irrigation"],
  MARKET_FACILITY: ["Fasilitas pasar", "Market facility"],
  MARKET_FEE_ADJUSTMENT: ["Retribusi pasar", "Market fee"],
  PUBLIC_EMPLOYMENT: ["Padat karya", "Public employment"],
  BUDGET: ["Rancangan anggaran", "Budget revision"],
  INFRASTRUCTURE: ["Infrastruktur", "Infrastructure"],
  ECONOMIC_DEVELOPMENT: ["Pengembangan ekonomi", "Economic development"],
  PUBLIC_SERVICES: ["Pelayanan publik", "Public services"],
  ADMINISTRATION: ["Administrasi", "Administration"],
  EMERGENCY: ["Dana darurat", "Emergency reserve"],
  scheduled: ["Terjadwal", "Scheduled"],
  nomination: ["Pendaftaran", "Nominations"],
  campaign: ["Kampanye", "Campaign"],
  voting: ["Pemungutan suara", "Voting"],
  tally: ["Penghitungan", "Tallying"],
  certified: ["Disahkan", "Certified"],
  runoff: ["Putaran lanjutan", "Runoff"],
  cancelled: ["Dibatalkan", "Cancelled"],
  deliberation: ["Musyawarah", "Deliberation"],
  approved: ["Disetujui", "Approved"],
  rejected: ["Ditolak", "Rejected"],
  draft: ["Rancangan", "Draft"],
  superseded: ["Arsip revisi", "Previous revision"],
  procurement: ["Pengadaan", "Procurement"],
  construction: ["Konstruksi", "Construction"],
  verification: ["Verifikasi", "Verification"],
  completed: ["Selesai", "Completed"],
  active: ["Berlaku", "Active"],
  expired: ["Berakhir", "Expired"],
  reserved: ["Dicadangkan", "Reserved"],
  awarded: ["Terpilih", "Awarded"],
  released: ["Dikembalikan", "Released"],
  roads: ["Jalan & konektivitas", "Roads & connectivity"],
  irrigation: ["Air & pertanian", "Water & agriculture"],
  market: ["Pasar & usaha", "Markets & business"],
  LUMBER: ["Kayu", "Lumber"],
  TOOLS: ["Peralatan", "Tools"],
};
const events: Record<string, [string, string]> = {
  "governance.activated": [
    "Pemerintahan mulai berjalan",
    "Governance activated",
  ],
  "governance.office.appointed": [
    "Wakil warga mulai bertugas",
    "Resident representative appointed",
  ],
  "governance.office.caretaker": [
    "Penjabat melanjutkan pelayanan",
    "Caretaker appointed",
  ],
  "governance.office.inactivity_warning": [
    "Peringatan keaktifan pejabat",
    "Office inactivity warning",
  ],
  "governance.office.limited_delegation": [
    "Kewenangan rutin didelegasikan",
    "Routine duties delegated",
  ],
  "governance.office.suspended": ["Jabatan ditangguhkan", "Office suspended"],
  "governance.proposal.submitted": [
    "Usulan warga diterima",
    "Citizen proposal submitted",
  ],
  "governance.proposal.approved": [
    "Usulan disetujui musyawarah",
    "Proposal approved by deliberation",
  ],
  "governance.proposal.rejected": [
    "Usulan ditolak musyawarah",
    "Proposal rejected by deliberation",
  ],
  "governance.deliberation.vote": [
    "Keputusan musyawarah dicatat",
    "Council decision recorded",
  ],
  "governance.project.authorized": [
    "Dana proyek dicadangkan",
    "Project funds committed",
  ],
  "governance.procurement.bid_reserved": [
    "Pasokan pengadaan dicadangkan",
    "Tender supply reserved",
  ],
  "governance.procurement.received": [
    "Material proyek diterima",
    "Project materials received",
  ],
  "governance.contract.paid": [
    "Tagihan pengadaan dibayar",
    "Procurement invoice paid",
  ],
  "governance.project.construction": [
    "Pembangunan dimulai",
    "Construction started",
  ],
  "governance.project.verified": [
    "Hasil pembangunan diverifikasi",
    "Construction independently verified",
  ],
  "governance.project.completed": [
    "Proyek selesai, manfaat diterapkan",
    "Project completed, benefits applied",
  ],
  "governance.election.scheduled": [
    "Jadwal pemilihan diumumkan",
    "Election schedule published",
  ],
  "governance.election.candidate_verified": [
    "Kandidat lolos verifikasi",
    "Candidate verified",
  ],
  "governance.election.roll_frozen": [
    "Daftar pemilih dikunci",
    "Electoral roll frozen",
  ],
  "governance.election.certified": [
    "Hasil pemilihan disahkan",
    "Election results certified",
  ],
  "governance.election.runoff": [
    "Pemilihan masuk putaran lanjutan",
    "Election proceeds to runoff",
  ],
  "governance.policy.scheduled": ["Kebijakan dijadwalkan", "Policy scheduled"],
  "governance.policy.expired": ["Masa kebijakan berakhir", "Policy expired"],
  "governance.budget.drafted": [
    "Rancangan anggaran disiapkan",
    "Budget revision drafted",
  ],
  "governance.budget.approved": [
    "Revisi anggaran disahkan",
    "Budget revision approved",
  ],
  "governance.public_work.accepted": [
    "Pekerjaan padat karya dimulai",
    "Public work accepted",
  ],
  "governance.public_work.paid": [
    "Upah padat karya dibayar",
    "Public work wages paid",
  ],
};

export function GovernanceDashboard() {
  const nusa = useNusa();
  const { locale, setLocale, region, setRegion } = nusa;
  const [view, setView] = useState<GovView | null>(null),
    [csrf, setCsrf] = useState(""),
    [state, setState] = useState("loading"),
    [busy, setBusy] = useState(false),
    [notice, setNotice] = useState(""),
    [failed, setFailed] = useState(false),
    [template, setTemplate] = useState("ROAD_UPGRADE"),
    [now, setNow] = useState(0),
    [selectedElection, setSelectedElection] = useState("");
  const sequence = useRef(0);
  const feedbackRef = useActionFeedback(notice);
  const en = locale === "en",
    tr = (a: string, b: string) => (en ? b : a),
    label = (k: string) => labels[k]?.[en ? 1 : 0] || k;
  const load = useCallback(async () => {
    const seq = ++sequence.current;
    try {
      const identity = await gameFetch("/v1/economy", { cache: "no-store" });
      if (!identity.ok) throw Error("offline");
      const session = await identity.json();
      if (!session.authenticated) {
        if (seq === sequence.current) {
          setState("anonymous");
          setView(null);
          setCsrf("");
        }
        return;
      }
      if (seq === sequence.current) setCsrf(session.csrf_token);
      const r = await gameFetch(
        `/v1/governance${region ? `?region_id=${region}` : ""}`,
        { cache: "no-store" },
      );
      if (!r.ok) throw Error("offline");
      const data: GovView = await r.json();
      if (seq === sequence.current) {
        setView(data);
        setNow(Date.parse(data.server_now));
        setState("ready");
      }
    } catch {
      if (seq === sequence.current) setState("offline");
    }
  }, [region]);
  useEffect(() => {
    const refresh = () => void load();
    window.addEventListener("nusa:refresh", refresh);
    return () => window.removeEventListener("nusa:refresh", refresh);
  }, [load]);

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), 5000);
    return () => {
      sequence.current++;
      clearInterval(id);
    };
  }, [load]);
  useEffect(() => {
    const id = setInterval(() => setNow((n) => n + 1000), 1000);
    return () => clearInterval(id);
  }, []);
  usePageAnchor(view);
  const n = (v: number) =>
      new Intl.NumberFormat(en ? "en-US" : "id-ID").format(v),
    date = (v: string) =>
      new Date(v).toLocaleString(en ? "en-GB" : "id-ID", {
        day: "2-digit",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      }),
    remaining = (v: string) => {
      const sec = Math.max(0, Math.ceil((Date.parse(v) - now) / 1000));
      return `${Math.floor(sec / 60)}m ${sec % 60}s`;
    };
  async function action(path: string, body: unknown = {}) {
    if (busy || state !== "ready") return;
    setBusy(true);
    setNotice("");
    try {
      let result: Record<string, any>;
      let ok = true;
      try {
        result = (await nusa.mutate(`/v1/governance/${path}`, body)) as Record<
          string,
          any
        >;
      } catch (err) {
        result = {
          error: err instanceof Error ? err.message : "connection_unavailable",
        };
        ok = false;
      }
      if (!ok) {
        const error: Record<string, [string, string]> = {
          insufficient_energy: [
            "Energi belum cukup; tunggu pemulihan.",
            "Insufficient energy; wait for recovery.",
          ],
          unconfirmed_action: [
            "Periksa tindakan sebelumnya melalui pemberitahuan di atas.",
            "Check the previous action using the notice above.",
          ],
          forbidden: [
            "Kewenangan atau konflik kepentingan tidak mengizinkan tindakan ini.",
            "Your authority or a conflict of interest prevents this action.",
          ],
          not_eligible: [
            "Syarat domisili, keaktifan, atau jabatan belum terpenuhi.",
            "Residency, activity or office eligibility requirements are not met.",
          ],
          insufficient_public_budget: [
            "Pagu anggaran atau kas yang tersedia belum mencukupi.",
            "Available budget authorization or treasury cash is insufficient.",
          ],
          insufficient_available_stock: [
            "Material tersedia belum mencukupi.",
            "Available materials are insufficient.",
          ],
          state_conflict: [
            "Tahap atau batas waktunya berubah. Data sudah diperbarui.",
            "The phase or deadline has changed. The view has been refreshed.",
          ],
          already_recorded: [
            "Pengajuan atau keputusan ini sudah tercatat.",
            "This submission or decision is already recorded.",
          ],
          invalid_request: [
            "Periksa isian dan batas parameter yang diizinkan.",
            "Check your inputs and the allowed parameter bounds.",
          ],
        };
        throw Error(
          error[result.error]?.[en ? 1 : 0] ||
            tr(
              "Tindakan belum berhasil. Coba lagi setelah koneksi pulih.",
              "The action could not be completed. Retry when connected.",
            ),
        );
      }
      setFailed(false);
      setNotice(
        result.receipt
          ? `${tr("Suara diterima. Bukti:", "Ballot accepted. Receipt:")} ${result.receipt.slice(0, 16)}…`
          : tr("Tindakan berhasil dicatat.", "Your action has been recorded."),
      );
      await load();
      notifyWorldChange();
    } catch (e) {
      setFailed(true);
      setNotice(
        e instanceof Error
          ? e.message
          : tr("Koneksi terputus.", "Connection lost."),
      );
      await load();
      notifyWorldChange();
    } finally {
      setBusy(false);
    }
  }
  const form = (
    e: FormEvent<HTMLFormElement>,
    fn: (data: FormData) => void,
  ) => {
    e.preventDefault();
    fn(new FormData(e.currentTarget));
  };
  const can = (p: string) => view?.permissions.includes(p) || false;
  const home = view?.citizen[0]?.region_id === view?.region_id,
    chief = view?.offices.find((o) => o.code === "KADES" || o.code === "LURAH"),
    budget = view?.budgets.find((b) => b.status === "approved"),
    performance = view?.performance[0],
    election =
      view?.elections.find((e) => e.election.id === selectedElection) ||
      view?.elections.find(
        (e) => Date.parse(e.election.nomination_opens_at) <= now,
      ) ||
      view?.elections[0];
  const disabled = busy || state !== "ready";
  return (
    <div className="app-shell foundation economy governance">
      <div className="main-shell">
        <main className="page-content f-content" id="main">
          <div className="page-heading">
            <div>
              <div className="eyebrow">
                {tr(
                  "WARGA · MUSYAWARAH · AMANAH",
                  "CITIZENS · DELIBERATION · TRUST",
                )}
              </div>
              <h1>
                {tr("Membangun desa, bersama.", "A village shaped together.")}
              </h1>
              <p>
                {tr(
                  "Dari suara warga menjadi keputusan yang mengubah dunia.",
                  "From a citizen’s voice to decisions that change the world.",
                )}
              </p>
            </div>
            {view && (
              <label className="g-region">
                <Globe2 size={17} />
                <select
                  aria-label={tr("Wilayah pemerintahan", "Governance region")}
                  value={region || view.region_id}
                  onChange={(e) => {
                    setState("loading");
                    setSelectedElection("");
                    setRegion(e.target.value);
                  }}
                >
                  {view.regions.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name}
                    </option>
                  ))}
                </select>
              </label>
            )}
          </div>
          {notice && (
            <div
              ref={feedbackRef}
              tabIndex={-1}
              data-action-feedback
              aria-atomic="true"
              role={failed ? "alert" : "status"}
              className={`g-notice ${failed ? "error" : ""}`}
            >
              {!failed && <Check size={17} />}
              <span>{notice}</span>
            </div>
          )}
          {state === "offline" && (
            <div role="alert" className="g-notice error">
              {tr(
                "Data terakhir ditampilkan. Tindakan tersedia setelah koneksi pulih.",
                "Showing the last known state. Actions resume when reconnected.",
              )}
            </div>
          )}
          {!view ? (
            <section className="g-welcome">
              <Landmark size={60} />
              <h2>
                {tr(
                  "Setiap warga punya peran.",
                  "Every citizen has a part to play.",
                )}
              </h2>
              <p>
                {tr(
                  state === "loading"
                    ? "Menghubungkan ke pemerintahan dunia…"
                    : "Masuk melalui profil ekonomimu untuk mengikuti musyawarah, mengajukan pembangunan, dan menggunakan hak suara.",
                  state === "loading"
                    ? "Connecting to world governance…"
                    : "Use your economy profile to deliberate, propose projects, and cast your ballot.",
                )}
              </p>
              {state === "loading" ? (
                <LoaderCircle className="spin" />
              ) : (
                <Link className="button primary" href="/#start">
                  {tr("Buka profil warga", "Open citizen profile")}
                  <ArrowRight size={17} />
                </Link>
              )}
            </section>
          ) : (
            <>
              <section className="g-hero">
                <div>
                  <div className="eyebrow">
                    {view.regions.find((r) => r.id === view.region_id)?.code} ·{" "}
                    {tr("BALAI WARGA", "CITIZEN HALL")}
                  </div>
                  <h2>
                    {tr(
                      "Kepercayaan tumbuh\ndari keputusan yang baik.",
                      "Trust grows from\nthoughtful decisions.",
                    )}
                  </h2>
                  <p>
                    {tr(
                      "Usulkan perubahan. Ikuti musyawarah. Lihat setiap dana bekerja untuk wilayahmu.",
                      "Propose a change. Join deliberation. See every public fund at work in your community.",
                    )}
                  </p>
                  <a className="button cream" href="#proposals">
                    {tr("Sampaikan aspirasi", "Share your proposal")}
                    <ArrowRight size={16} />
                  </a>
                </div>
                <div className="g-civic-art" aria-hidden="true">
                  <div className="g-art-orbit" />
                  <Landmark size={114} strokeWidth={0.8} />
                  <span className="g-art-leaf">
                    <Sprout size={45} strokeWidth={1} />
                  </span>
                  <div className="g-art-caption">
                    {tr(
                      "SUARA · TANGGUNG JAWAB · MASA DEPAN",
                      "VOICE · RESPONSIBILITY · TOMORROW",
                    )}
                  </div>
                </div>
                <div className="g-hero-stamp">
                  <ShieldCheck size={15} />
                  {tr(
                    "Keputusan tercatat. Dana dapat ditelusuri.",
                    "Recorded decisions. Traceable public funds.",
                  )}
                </div>
              </section>
              <div className="g-stats">
                <div>
                  <span>
                    <Users size={17} />
                    {tr("Kepercayaan warga", "Public trust")}
                  </span>
                  <strong>
                    {performance?.trust ?? 50}
                    <small>/100</small>
                  </strong>
                  <div className="g-meter">
                    <i style={{ width: `${performance?.trust ?? 50}%` }} />
                  </div>
                </div>
                <div>
                  <span>
                    <Scale size={17} />
                    {tr("Kinerja pemerintahan", "Governance index")}
                  </span>
                  <strong>
                    {performance?.governance_index ?? 50}
                    <small>/100</small>
                  </strong>
                  <small>
                    {tr(
                      "Kesejahteraan, proyek, anggaran & integritas",
                      "Welfare, projects, budget & integrity",
                    )}
                  </small>
                </div>
                <div>
                  <span>
                    <Wallet size={17} />
                    {tr("Kas tersedia", "Available treasury")}
                  </span>
                  <strong>
                    {n(view.treasury.cash_minor)}
                    <small> NUS</small>
                  </strong>
                  <small>
                    {n(view.treasury.escrow_minor)} NUS{" "}
                    {tr("terikat di escrow", "held in escrow")}
                  </small>
                </div>
                <div>
                  <span>
                    <FileText size={17} />
                    {tr("Ruang musyawarah", "Deliberation room")}
                  </span>
                  <strong>
                    {
                      view.proposals.filter((p) => p.status === "deliberation")
                        .length
                    }
                    <small> {tr("usulan", "proposals")}</small>
                  </strong>
                  <small>
                    {tr(
                      "Kuorum 2 dari 3 kursi peninjau",
                      "Quorum: 2 of 3 reviewing seats",
                    )}
                  </small>
                </div>
              </div>
              <div className="g-two">
                <section className="g-panel" id="offices">
                  <div className="g-section-title">
                    <h2>
                      <Landmark size={18} />
                      {tr("Yang mengemban amanah", "Serving the community")}
                    </h2>
                    <span className="g-tag">
                      {tr("Jabatan aktif", "Active offices")}
                    </span>
                  </div>
                  <div className="g-chief">
                    <span className="g-avatar">
                      <Landmark size={26} />
                    </span>
                    <div>
                      <small>{label(chief?.code || "KADES")}</small>
                      <strong>{chief?.name || "—"}</strong>
                      <p>
                        {chief?.caretaker
                          ? tr(
                              "Penjabat · kewenangan terbatas",
                              "Caretaker · limited authority",
                            )
                          : tr("Masa jabatan hingga", "Term ends")}{" "}
                        {chief && date(chief.ends_at)}
                      </p>
                    </div>
                    <ShieldCheck size={23} />
                  </div>
                  {view.offices
                    .filter((o) => o !== chief)
                    .map((o) => (
                      <div className="g-office" key={o.seat_id}>
                        <span className="g-initial">
                          {o.code === "BPD" ? o.seat_no : <Wallet size={15} />}
                        </span>
                        <div>
                          <strong>{o.name}</strong>
                          <small>
                            {label(o.code)}
                            {o.code === "BPD"
                              ? ` · ${tr("Kursi", "Seat")} ${o.seat_no}`
                              : ""}
                          </small>
                        </div>
                        <span className="g-tag">
                          {o.holder_id === view.actor_id
                            ? tr("Kamu", "You")
                            : o.kind === "official"
                              ? "NPC"
                              : tr("Warga", "Citizen")}
                        </span>
                      </div>
                    ))}
                  {home &&
                    view.regions.find((r) => r.id === view.region_id)
                      ?.region_type === "village" &&
                    !view.offices.some(
                      (o) => o.holder_id === view.actor_id,
                    ) && (
                      <button
                        className="button secondary full"
                        disabled={disabled}
                        onClick={() =>
                          void action("council/apply", {
                            region_id: view.region_id,
                          })
                        }
                      >
                        <Users size={16} />
                        {tr(
                          "Daftar sebagai wakil warga",
                          "Apply as a citizen representative",
                        )}
                      </button>
                    )}
                  <p className="g-note">
                    {tr(
                      "Kursi BPD alpha tersedia bagi warga memenuhi syarat, menggantikan kursi NPC. Kepala desa dipilih; lurah ditunjuk.",
                      "In alpha, qualified residents can replace NPC council seats. Village chiefs are elected; urban administrators are appointed.",
                    )}
                  </p>
                </section>
                <section className="g-panel" id="elections">
                  <div className="g-section-title">
                    <h2>
                      <Vote size={19} />
                      {tr("Suaramu, arah desamu", "Your vote, your village")}
                    </h2>
                    <span className="g-tag gold">
                      {election
                        ? label(election.election.status)
                        : tr("Belum dijadwalkan", "Not scheduled")}
                    </span>
                  </div>
                  {view.elections.length > 1 && (
                    <label className="g-election-select">
                      {tr("Kontestasi", "Election cycle")}
                      <select
                        value={election?.election.id}
                        onChange={(e) => setSelectedElection(e.target.value)}
                      >
                        {view.elections.map((x) => (
                          <option key={x.election.id} value={x.election.id}>
                            {tr("Siklus", "Cycle")} {x.election.cycle_no} ·{" "}
                            {label(x.election.status)}
                            {x.election.round === 2
                              ? ` · ${tr("Putaran 2", "Round 2")}`
                              : ""}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {election ? (
                    <>
                      <div className="g-election-heading">
                        <div className="eyebrow">
                          {tr(
                            "PEMILIHAN KEPALA DESA",
                            "VILLAGE CHIEF ELECTION",
                          )}{" "}
                          · {election.election.cycle_no}
                        </div>
                        <h3>
                          {
                            view.regions.find((r) => r.id === view.region_id)
                              ?.name
                          }
                        </h3>
                        <p>
                          <Clock3 size={13} />
                          {tr("Voting", "Voting")}{" "}
                          {date(election.election.voting_opens_at)} —{" "}
                          {date(election.election.voting_closes_at)}
                        </p>
                      </div>
                      <div className="g-timeline">
                        {["nomination", "campaign", "voting", "certified"].map(
                          (p, i) => (
                            <div
                              key={p}
                              className={
                                election.election.status === p ? "current" : ""
                              }
                            >
                              <span>{i + 1}</span>
                              <small>{label(p)}</small>
                            </div>
                          ),
                        )}
                      </div>
                      <div className="g-candidates">
                        {election.candidates.map((c, i) => (
                          <div className="g-candidate" key={c.actor_id}>
                            <span className="g-ballot-no">
                              {String(i + 1).padStart(2, "0")}
                            </span>
                            <div>
                              <strong>{c.name}</strong>
                              <small>{label(c.manifesto.focus)}</small>
                              {c.manifesto.statement && (
                                <p>{c.manifesto.statement}</p>
                              )}
                            </div>
                            {election.can_vote && (
                              <button
                                className="button secondary small-button"
                                disabled={disabled}
                                onClick={() =>
                                  void action(
                                    `elections/${election.election.id}/ballots`,
                                    { candidate_id: c.actor_id },
                                  )
                                }
                              >
                                {tr("Pilih", "Vote")}
                              </button>
                            )}
                            {election.results && (
                              <b>
                                {(
                                  (election.results.find(
                                    (r) => r.actor_id === c.actor_id,
                                  )?.score_ppm || 0) / 10000
                                ).toFixed(2)}
                                %
                              </b>
                            )}
                          </div>
                        ))}
                      </div>
                      {election.my_receipt && (
                        <div className="g-receipt">
                          <ShieldCheck size={17} />
                          <span>
                            {tr(
                              "Suaramu sudah diterima. Pilihan tetap rahasia.",
                              "Your ballot is accepted. Your choice remains private.",
                            )}
                            <code>{election.my_receipt}</code>
                          </span>
                        </div>
                      )}
                      {election.can_nominate &&
                        !election.candidates.some(
                          (c) => c.actor_id === view.actor_id,
                        ) && (
                          <details className="g-details">
                            <summary>
                              {tr(
                                "Daftarkan pencalonanmu",
                                "Register your candidacy",
                              )}
                              <ArrowRight size={15} />
                            </summary>
                            <form
                              onSubmit={(e) =>
                                form(
                                  e,
                                  (d) =>
                                    void action(
                                      `elections/${election.election.id}/candidates`,
                                      {
                                        focus: d.get("focus"),
                                        statement: d.get("statement"),
                                      },
                                    ),
                                )
                              }
                            >
                              <label>
                                {tr("Prioritas", "Priority")}
                                <select name="focus">
                                  {["roads", "irrigation", "market"].map(
                                    (k) => (
                                      <option key={k} value={k}>
                                        {label(k)}
                                      </option>
                                    ),
                                  )}
                                </select>
                              </label>
                              <label>
                                {tr("Visi singkat", "Your manifesto")}
                                <textarea
                                  name="statement"
                                  required
                                  maxLength={1500}
                                  placeholder={tr(
                                    "Apa yang ingin kamu perbaiki?",
                                    "What would you improve?",
                                  )}
                                />
                              </label>
                              <button
                                className="button primary"
                                disabled={disabled}
                              >
                                {tr("Ajukan pencalonan", "Submit candidacy")}
                                <ArrowRight size={15} />
                              </button>
                            </form>
                          </details>
                        )}
                      <p className="g-note">
                        {tr(
                          "Pemilih dikunci saat voting dibuka. Satu warga, satu suara. Hasil tersedia setelah pengesahan. Bobot pemain naik hingga 40% pada 20 suara sah.",
                          "The voter roll freezes when voting opens. One citizen, one ballot. Results open after certification. Player weight scales to 40% at 20 valid ballots.",
                        )}
                      </p>
                    </>
                  ) : (
                    <div className="g-empty">
                      <Vote size={30} />
                      <p>
                        {tr(
                          "Pemilihan alpha dibuka di Sumberjati. Wilayah lain tetap dilayani pejabat NPC.",
                          "Alpha elections open in Sumberjati. NPC officials continue serving other regions.",
                        )}
                      </p>
                    </div>
                  )}
                  <details className="g-rules">
                    <summary>
                      {tr("Aturan waktu alpha", "Published alpha clock")}
                    </summary>
                    <p>
                      {tr(
                        "Pendaftaran 5 menit · kampanye 5 menit · voting 5 menit · pengesahan 1 menit. Masa jabatan 90 hari nyata. Syarat alpha: level 5, masa akun dan domisili 0 hari; batas 2 masa jabatan seumur hidup.",
                        "Nomination 5 min · campaign 5 min · voting 5 min · certification 1 min. Terms last 90 real days. Alpha eligibility: level 5, no account or residency waiting period; 2 lifetime terms maximum.",
                      )}
                    </p>
                    <small>{view.rules.version}</small>
                  </details>
                </section>
              </div>
              <section className="g-panel" id="proposals">
                <div className="g-section-title">
                  <div>
                    <div className="eyebrow">
                      {tr(
                        "DARI WARGA, UNTUK WILAYAH",
                        "FROM CITIZENS, FOR THE COMMUNITY",
                      )}
                    </div>
                    <h2>{tr("Ruang musyawarah", "The deliberation room")}</h2>
                  </div>
                  <MessageSquare size={23} />
                </div>
                <div className="g-proposal-layout">
                  <div className="g-proposal-form">
                    <h3>
                      {tr("Apa yang perlu berubah?", "What needs to change?")}
                    </h3>
                    <p className="g-note">
                      {tr(
                        "Usulan dibahas oleh 3 peninjau. Mayoritas dengan kuorum 2 menentukan keputusan; suara imbang ditunda.",
                        "Three reviewers deliberate. A majority with a quorum of two decides; a tied vote is deferred.",
                      )}
                    </p>
                    {home ? (
                      <form
                        onSubmit={(e) =>
                          form(e, (d) => {
                            const parameters: Record<string, string | number> =
                              {};
                            if (template === "ROAD_UPGRADE")
                              parameters.route_id = String(d.get("route_id"));
                            if (template === "MARKET_FEE_ADJUSTMENT") {
                              parameters.fee_bp = Number(d.get("fee_bp"));
                              parameters.duration_ticks = Number(
                                d.get("duration_ticks"),
                              );
                            }
                            if (template === "PUBLIC_EMPLOYMENT") {
                              parameters.jobs = Number(d.get("jobs"));
                              parameters.wage_minor = Number(
                                d.get("wage_minor"),
                              );
                              parameters.duration_ticks = Number(
                                d.get("duration_ticks"),
                              );
                            }
                            void action("proposals", {
                              region_id: view.region_id,
                              template_code: template,
                              parameters,
                            });
                          })
                        }
                      >
                        <label>
                          {tr("Jenis usulan", "Proposal template")}
                          <select
                            value={template}
                            onChange={(e) => setTemplate(e.target.value)}
                          >
                            {[
                              ...view.rules.projects.map((p) => p.code),
                              "MARKET_FEE_ADJUSTMENT",
                              "PUBLIC_EMPLOYMENT",
                            ].map((k) => (
                              <option key={k} value={k}>
                                {label(k)}
                              </option>
                            ))}
                          </select>
                        </label>
                        {template === "ROAD_UPGRADE" && (
                          <label>
                            {tr("Rute jalan", "Road route")}
                            <select name="route_id" required defaultValue="">
                              <option value="">
                                {tr("Pilih tujuan", "Choose destination")}
                              </option>
                              {view.routes
                                .filter((r) => r.infrastructure < 100)
                                .map((r) => (
                                  <option key={r.id} value={r.id}>
                                    {
                                      view.regions.find(
                                        (x) => x.id === r.destination_id,
                                      )?.name
                                    }{" "}
                                    · {r.infrastructure}/100
                                  </option>
                                ))}
                            </select>
                          </label>
                        )}
                        {view.rules.projects.find(
                          (p) => p.code === template,
                        ) && (
                          <div className="g-cost">
                            {(() => {
                              const p = view.rules.projects.find(
                                (p) => p.code === template,
                              )!;
                              return (
                                <>
                                  <strong>
                                    {tr("Plafon", "Ceiling")}{" "}
                                    {n(p.ceiling_minor)} NUS
                                  </strong>
                                  <span>
                                    {p.lumber} {label("LUMBER")} · {p.tools}{" "}
                                    {label("TOOLS")} · {p.labor}{" "}
                                    {tr("tenaga kerja", "labor units")}
                                  </span>
                                </>
                              );
                            })()}
                          </div>
                        )}
                        {template === "MARKET_FEE_ADJUSTMENT" && (
                          <label>
                            {tr(
                              "Retribusi (basis poin)",
                              "Market fee (basis points)",
                            )}
                            <input
                              name="fee_bp"
                              type="number"
                              min={75}
                              max={125}
                              defaultValue={100}
                              required
                            />
                            <small>75–125 bp · 0.75–1.25%</small>
                          </label>
                        )}
                        {template === "PUBLIC_EMPLOYMENT" && (
                          <div className="g-form-pair">
                            <label>
                              {tr("Jumlah pekerjaan", "Job openings")}
                              <input
                                name="jobs"
                                type="number"
                                min={1}
                                max={20}
                                defaultValue={5}
                                required
                              />
                            </label>
                            <label>
                              {tr("Upah per warga", "Wage per citizen")}
                              <input
                                name="wage_minor"
                                type="number"
                                min={30}
                                max={100}
                                defaultValue={50}
                                required
                              />
                            </label>
                          </div>
                        )}
                        {[
                          "MARKET_FEE_ADJUSTMENT",
                          "PUBLIC_EMPLOYMENT",
                        ].includes(template) && (
                          <label>
                            {tr(
                              "Durasi (tick dunia)",
                              "Duration (world ticks)",
                            )}
                            <input
                              name="duration_ticks"
                              type="number"
                              min={8}
                              max={40}
                              defaultValue={8}
                              required
                            />
                            <small>
                              {tr(
                                "Berlaku paling cepat tick berikutnya. Jeda 8 tick setelah berakhir.",
                                "Starts from the next tick. Eight-tick cooldown after expiry.",
                              )}
                            </small>
                          </label>
                        )}
                        <button
                          className="button primary full"
                          disabled={disabled}
                        >
                          {tr("Kirim usulan", "Submit proposal")}
                          <ArrowRight size={16} />
                        </button>
                      </form>
                    ) : (
                      <p className="g-empty">
                        {tr(
                          "Pengajuan tersedia di wilayah domisilimu.",
                          "Submit proposals in your home region.",
                        )}
                      </p>
                    )}
                  </div>
                  <div className="g-proposal-list">
                    {!view.proposals.length && (
                      <div className="g-empty">
                        <MessageSquare size={28} />
                        <h3>
                          {tr(
                            "Percakapan dimulai darimu.",
                            "The conversation starts with you.",
                          )}
                        </h3>
                        <p>
                          {tr(
                            "Belum ada usulan. Sampaikan perubahan pertama untuk wilayah ini.",
                            "No proposals yet. Share the first change for this community.",
                          )}
                        </p>
                      </div>
                    )}
                    {view.proposals.map((p) => (
                      <article key={p.id} className="g-proposal">
                        <div className="g-row">
                          <strong>{label(p.template)}</strong>
                          <span className="g-tag">{label(p.status)}</span>
                        </div>
                        <p>
                          {p.author_name} · {p.votes_yes}/{p.votes_total}{" "}
                          {tr("setuju", "approve")}
                          {p.status === "deliberation" && (
                            <>
                              {" "}
                              · <Clock3 size={12} /> {remaining(p.closes_at)}
                            </>
                          )}
                        </p>
                        {p.status === "deliberation" &&
                          can("proposal.review") &&
                          !p.my_vote_cast &&
                          p.author_id !== view.actor_id && (
                            <div className="g-actions">
                              <button
                                disabled={disabled}
                                className="button secondary small-button"
                                onClick={() =>
                                  void action(`proposals/${p.id}/decisions`, {
                                    approve: true,
                                  })
                                }
                              >
                                <Check size={14} />
                                {tr("Setuju", "Approve")}
                              </button>
                              <button
                                disabled={disabled}
                                className="button secondary small-button"
                                onClick={() =>
                                  void action(`proposals/${p.id}/decisions`, {
                                    approve: false,
                                  })
                                }
                              >
                                {tr("Tolak", "Reject")}
                              </button>
                            </div>
                          )}
                        {p.status === "approved" &&
                          can("policy.enact") &&
                          [
                            "MARKET_FEE_ADJUSTMENT",
                            "PUBLIC_EMPLOYMENT",
                          ].includes(p.template) &&
                          !view.policies.some(
                            (x) => x.proposal_id === p.id,
                          ) && (
                            <button
                              disabled={disabled}
                              className="button secondary small-button"
                              onClick={() =>
                                void action(`policies/${p.id}/enact`)
                              }
                            >
                              {tr("Tetapkan kebijakan", "Enact policy")}
                            </button>
                          )}
                        <details className="g-discussion">
                          <summary>
                            {tr("Diskusi warga", "Citizen discussion")} (
                            {p.comments.length})
                          </summary>
                          {p.comments.map((c, i) => (
                            <p key={i}>
                              <strong>{c.author_name}</strong>
                              <br />
                              {c.body}
                            </p>
                          ))}
                          {home && (
                            <form
                              onSubmit={(e) =>
                                form(
                                  e,
                                  (d) =>
                                    void action(`proposals/${p.id}/comments`, {
                                      body: d.get("body"),
                                    }),
                                )
                              }
                            >
                              <label>
                                {tr("Komentar", "Comment")}
                                <textarea
                                  name="body"
                                  maxLength={1000}
                                  required
                                />
                              </label>
                              <button
                                className="button secondary small-button"
                                disabled={disabled}
                              >
                                {tr("Kirim komentar", "Send comment")}
                              </button>
                            </form>
                          )}
                        </details>
                      </article>
                    ))}
                  </div>
                </div>
              </section>
              <section id="finance" className="g-panel">
                <div className="g-section-title">
                  <h2>
                    <Wallet size={19} />
                    {tr(
                      "Anggaran yang bisa diikuti",
                      "Follow the public budget",
                    )}
                  </h2>
                  <span className="g-tag">
                    {tr("Revisi", "Revision")} {budget?.revision || 1}
                  </span>
                </div>
                <p className="g-note">
                  {tr(
                    "Pagu adalah izin belanja. Kas berasal dari ledger; komitmen dicadangkan dalam escrow. Persetujuan anggaran tidak menciptakan uang.",
                    "Authorization permits spending. Cash comes from the ledger; commitments are held in escrow. Budget approval does not create money.",
                  )}
                </p>
                <div className="g-table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>{tr("Bidang", "Category")}</th>
                        <th>{tr("Pagu", "Authorized")}</th>
                        <th>{tr("Realisasi", "Spent")}</th>
                        <th>{tr("Komitmen", "Committed")}</th>
                        <th>{tr("Tersisa", "Uncommitted")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {budget?.lines.map((l) => (
                        <tr key={l.category}>
                          <td>{label(l.category)}</td>
                          <td>{n(l.authorized_minor)}</td>
                          <td>{n(l.spent_minor)}</td>
                          <td>{n(l.committed_minor)}</td>
                          <td>
                            {n(
                              l.authorized_minor -
                                l.spent_minor -
                                l.committed_minor,
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {can("budget.draft") && (
                  <details className="g-details">
                    <summary>
                      {tr(
                        "Siapkan revisi anggaran",
                        "Prepare a budget revision",
                      )}
                      <ArrowRight size={15} />
                    </summary>
                    <form
                      onSubmit={(e) =>
                        form(
                          e,
                          (d) =>
                            void action("budgets", {
                              region_id: view.region_id,
                              lines: Object.fromEntries(
                                budget!.lines.map((l) => [
                                  l.category,
                                  Number(d.get(l.category)),
                                ]),
                              ),
                            }),
                        )
                      }
                    >
                      <div className="g-budget-inputs">
                        {budget?.lines.map((l) => (
                          <label key={l.category}>
                            {label(l.category)}
                            <input
                              type="number"
                              required
                              min={l.spent_minor + l.committed_minor}
                              max={1000000000}
                              name={l.category}
                              defaultValue={l.authorized_minor}
                            />
                          </label>
                        ))}
                      </div>
                      <button disabled={disabled} className="button primary">
                        {tr("Simpan rancangan baru", "Save new draft")}
                      </button>
                    </form>
                  </details>
                )}
                <div className="g-revisions">
                  {view.budgets
                    .filter((b) => b.id !== budget?.id)
                    .map((b) => (
                      <div className="g-row" key={b.id}>
                        <span>
                          {tr("Revisi", "Revision")} {b.revision} ·{" "}
                          {label(b.status)}
                        </span>
                        {can("budget.draft") &&
                          b.status === "draft" &&
                          !b.proposal_id && (
                            <button
                              disabled={disabled}
                              className="button secondary small-button"
                              onClick={() =>
                                void action(`budgets/${b.id}/submit`)
                              }
                            >
                              {tr("Ajukan ke peninjau", "Submit for review")}
                            </button>
                          )}
                      </div>
                    ))}
                </div>
              </section>
              <div className="g-two">
                <section className="g-panel" id="projects">
                  <div className="g-section-title">
                    <h2>
                      <Sprout size={19} />
                      {tr("Pembangunan nyata", "Projects taking shape")}
                    </h2>
                    <span className="g-tag">{view.projects.length}</span>
                  </div>
                  {!view.projects.length && (
                    <p className="g-empty">
                      {tr(
                        "Proyek muncul setelah usulan pembangunan disetujui.",
                        "Projects appear after a development proposal is approved.",
                      )}
                    </p>
                  )}
                  {view.projects.map((p) => (
                    <article className="g-project" key={p.id}>
                      <div className="g-row">
                        <strong>{label(p.template)}</strong>
                        <span className="g-tag">{label(p.status)}</span>
                      </div>
                      <div className="g-project-steps">
                        {[
                          "approved",
                          "procurement",
                          "construction",
                          "verification",
                          "completed",
                        ].map((k) => (
                          <i
                            key={k}
                            className={k === p.status ? "active" : ""}
                            title={label(k)}
                          />
                        ))}
                      </div>
                      <p>
                        {tr("Plafon", "Ceiling")} {n(p.ceiling_minor)} NUS
                        {p.finish_at && p.status === "construction"
                          ? ` · ${remaining(p.finish_at)}`
                          : ""}
                      </p>
                      {p.status === "approved" && can("project.authorize") && (
                        <button
                          className="button secondary small-button"
                          disabled={disabled}
                          onClick={() =>
                            void action(`projects/${p.id}/authorize`)
                          }
                        >
                          {tr(
                            "Otorisasi & cadangkan dana",
                            "Authorize & reserve funds",
                          )}
                        </button>
                      )}
                      {p.status === "verification" &&
                        can("audit.verify") &&
                        !p.verified_by && (
                          <button
                            className="button secondary small-button"
                            disabled={disabled}
                            onClick={() =>
                              void action(`projects/${p.id}/verify`)
                            }
                          >
                            {tr("Verifikasi hasil", "Verify construction")}
                          </button>
                        )}
                      {p.status === "verification" &&
                        p.verified_by &&
                        can("payment.execute") && (
                          <button
                            className="button secondary small-button"
                            disabled={disabled}
                            onClick={() =>
                              void action(`projects/${p.id}/complete`)
                            }
                          >
                            {tr(
                              "Selesaikan pembayaran proyek",
                              "Settle project",
                            )}
                          </button>
                        )}
                      <details className="g-discussion">
                        <summary>
                          {tr(
                            "Material & pengadaan",
                            "Materials & procurement",
                          )}
                        </summary>
                        <p>
                          {p.requirements
                            .map((r) => `${r.quantity} ${label(r.commodity)}`)
                            .join(" · ")}
                        </p>
                        {p.bids.map((b) => (
                          <div className="g-bid" key={b.id}>
                            <span>
                              <strong>{b.business_name}</strong>
                              <small>
                                {b.quantity} {label(b.commodity)} ×{" "}
                                {n(b.unit_price_minor)} NUS
                              </small>
                            </span>
                            <span className="g-tag">
                              {b.paid_at
                                ? tr("Dibayar", "Paid")
                                : label(b.status)}
                            </span>
                            {b.contract_id &&
                              !b.paid_at &&
                              can("payment.execute") && (
                                <button
                                  className="button secondary small-button"
                                  disabled={disabled}
                                  onClick={() =>
                                    void action(
                                      `contracts/${b.contract_id}/pay`,
                                    )
                                  }
                                >
                                  {tr("Bayar", "Pay")}
                                </button>
                              )}
                          </div>
                        ))}
                        {p.status === "procurement" &&
                          view.businesses.length > 0 && (
                            <form
                              onSubmit={(e) =>
                                form(
                                  e,
                                  (d) =>
                                    void action(`projects/${p.id}/bids`, {
                                      business_id: d.get("business_id"),
                                      commodity: d.get("commodity"),
                                      unit_price_minor: Number(d.get("price")),
                                    }),
                                )
                              }
                            >
                              <label>
                                {tr("Usaha pemasok", "Supplying business")}
                                <select name="business_id">
                                  {view.businesses.map((b) => (
                                    <option key={b.id} value={b.id}>
                                      {b.name}
                                    </option>
                                  ))}
                                </select>
                              </label>
                              <div className="g-form-pair">
                                <label>
                                  {tr("Material", "Material")}
                                  <select name="commodity">
                                    {p.requirements.map((r) => (
                                      <option
                                        key={r.commodity}
                                        value={r.commodity}
                                      >
                                        {label(r.commodity)}
                                      </option>
                                    ))}
                                  </select>
                                </label>
                                <label>
                                  {tr("Harga per unit", "Unit price")}
                                  <input
                                    name="price"
                                    type="number"
                                    min={1}
                                    max={1000000}
                                    defaultValue={20}
                                    required
                                  />
                                </label>
                              </div>
                              <p className="g-note">
                                {tr(
                                  "Pasokan harus tersedia dan akan dicadangkan. Usaha milik pengusul, peninjau, pemberi otorisasi, atau pembayar dilarang; riwayat pemilik 30 hari diperiksa.",
                                  "Supply must exist and will be reserved. Businesses owned by the proposer, reviewers, authorizer or payer are excluded, including 30 days of ownership history.",
                                )}
                              </p>
                              <button
                                className="button secondary"
                                disabled={disabled}
                              >
                                {tr("Ajukan penawaran", "Submit bid")}
                              </button>
                            </form>
                          )}
                      </details>
                    </article>
                  ))}
                  <p className="g-note">
                    {tr(
                      "Manfaat baru diterapkan sesudah material diterima, konstruksi selesai, dan verifikasi independen.",
                      "Benefits apply after material delivery, completed construction, and independent verification.",
                    )}
                  </p>
                </section>
                <section className="g-panel" id="policies">
                  <div className="g-section-title">
                    <h2>
                      <Scale size={19} />
                      {tr("Kebijakan & kesempatan", "Policies & opportunities")}
                    </h2>
                  </div>
                  {!view.policies.length && (
                    <div className="g-empty">
                      <Scale size={28} />
                      <p>
                        {tr(
                          "Belum ada kebijakan baru. Usulkan retribusi pasar atau program padat karya melalui musyawarah.",
                          "No new policies yet. Propose a market fee or public employment program through deliberation.",
                        )}
                      </p>
                    </div>
                  )}
                  {view.policies.map((p) => (
                    <article key={p.id} className="g-policy">
                      <div className="g-row">
                        <strong>{label(p.code)}</strong>
                        <span className="g-tag">{label(p.status)}</span>
                      </div>
                      <p>
                        {p.code === "MARKET_FEE_ADJUSTMENT"
                          ? `${(p.parameters.fee_bp || 0) / 100}%`
                          : `${p.jobs_taken}/${p.parameters.jobs} ${tr("pekerjaan diambil", "jobs taken")} · ${p.parameters.wage_minor} NUS`}
                      </p>
                      <small>
                        {tr("Tick", "Ticks")} {p.effective_tick}–
                        {p.expires_tick}
                      </small>
                      {home &&
                        p.code === "PUBLIC_EMPLOYMENT" &&
                        p.status === "active" &&
                        !p.my_job_taken &&
                        p.jobs_taken < (p.parameters.jobs || 0) && (
                          <button
                            disabled={disabled}
                            className="button secondary small-button"
                            onClick={() =>
                              void action(`public-work/${p.id}/accept`)
                            }
                          >
                            {tr(
                              "Ambil pekerjaan 5 menit",
                              "Take a 5-minute job",
                            )}
                            <ArrowRight size={14} />
                          </button>
                        )}
                    </article>
                  ))}
                  {view.public_work.map((w) => (
                    <p key={w.id} className="g-work">
                      <Clock3 size={15} />
                      {w.status === "running"
                        ? `${tr("Pekerjaanmu selesai dalam", "Your work finishes in")} ${remaining(w.finish_at)}`
                        : `${tr("Upah diterima", "Wages received")} ${w.wage_minor} NUS`}
                    </p>
                  ))}
                  <div className="g-principle">
                    <ShieldCheck size={25} />
                    <div>
                      <h3>
                        {tr("Amanah punya batas.", "Authority has boundaries.")}
                      </h3>
                      <p>
                        {tr(
                          "Pejabat hanya bertindak di wilayah dan masa tugasnya. Penjabat menjaga kewajiban yang sudah berjalan. Setiap pergantian mempertahankan aset dan program desa.",
                          "Officials act within their region and term. Caretakers maintain existing obligations. Succession preserves community assets and programs.",
                        )}
                      </p>
                    </div>
                  </div>
                </section>
              </div>
              <section className="g-panel" id="audit">
                <div className="g-section-title">
                  <h2>
                    <BookOpen size={19} />
                    {tr("Jejak keputusan publik", "The public decision trail")}
                  </h2>
                  <span className="g-tag">
                    <ShieldCheck size={12} />
                    {tr("Tercatat permanen", "Append-only record")}
                  </span>
                </div>
                <div className="g-audit">
                  {view.audit.slice(0, 12).map((a) => (
                    <div key={a.id}>
                      <span className="g-audit-dot" />
                      <div>
                        <strong>
                          {events[a.event_key]?.[en ? 1 : 0] ||
                            tr(
                              "Peristiwa pemerintahan dicatat",
                              "Governance event recorded",
                            )}
                        </strong>
                        {typeof a.payload?.template_key === "string" && (
                          <small>{label(a.payload.template_key)}</small>
                        )}
                      </div>
                      <time>{date(a.created_at)}</time>
                    </div>
                  ))}
                </div>
              </section>
            </>
          )}
        </main>
      </div>
    </div>
  );
}
