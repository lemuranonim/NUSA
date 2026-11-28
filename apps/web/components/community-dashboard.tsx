"use client";
import { useActionFeedback } from "../lib/use-action-feedback";
import { gameFetch } from "../lib/api-client";
import Link from "./localized-link";
import { usePageAnchor } from "../lib/use-page-anchor";
import { useSearchParams } from "next/navigation";
import { useNusa, notifyWorldChange } from "./nusa-provider";
import { applyConnectionReceipt, isConnectionAction, type ConnectionPending } from "../lib/social-connections";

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
  Bell,
  BookOpen,
  CalendarDays,
  Check,
  ChevronRight,
  Clock3,
  Compass,
  Globe2,
  HeartHandshake,
  Landmark,
  Leaf,
  LoaderCircle,
  Mail,
  MessageSquare,
  Plus,
  RefreshCw,
  ShieldCheck,
  Sprout,
  Store,
  Users,
  Wallet,
} from "lucide-react";
import type {
  SocialView,
  SocialMessage,
  SocialOrganization,
  SocialEvent,
  OrganizationDetail,
} from "../lib/social-types";

const vocabulary: Record<string, [string, string]> = {
  region: ["Diskusi wilayah", "Regional feed"],
  neighborhood: ["Lingkungan", "Neighborhood"],
  organization: ["Organisasi", "Organization"],
  dm: ["Pesan langsung", "Direct messages"],
  community: ["Komunitas warga", "Community group"],
  cooperative: ["Koperasi", "Cooperative"],
  professional: ["Asosiasi profesi", "Professional association"],
  education_culture: ["Pendidikan & budaya", "Education & culture"],
  registration: ["Pendaftaran", "Registration"],
  active: ["Aktif", "Active"],
  pending: ["Menunggu persetujuan", "Pending approval"],
  chairperson: ["Ketua", "Chairperson"],
  treasurer: ["Bendahara", "Treasurer"],
  moderator: ["Moderator", "Moderator"],
  member: ["Anggota", "Member"],
  voting: ["Pemungutan suara", "Voting"],
  approved: ["Mandat disetujui", "Approved mandate"],
  rejected: ["Ditolak", "Rejected"],
  expired: ["Kedaluwarsa", "Expired"],
  executed: ["Dilaksanakan", "Executed"],
  cancelled: ["Dibatalkan", "Cancelled"],
  contribution: ["Kontribusi dibuka", "Contributions open"],
  completed: ["Selesai", "Completed"],
  failed: ["Target belum tercapai", "Target not met"],
  GOTONG_ROYONG: ["Gotong royong", "Community work"],
  COMMUNITY_MEETING: ["Pertemuan warga", "Community meeting"],
  TRAINING: ["Pelatihan", "Training"],
  FESTIVAL: ["Festival", "Festival"],
  RELIEF: ["Bantuan komunitas", "Community relief"],
  SPEND: ["Pembayaran organisasi", "Organization payment"],
  APPOINT: ["Pemilihan pengurus", "Officer appointment"],
  MARKET_ORDER: ["Order pasar koperasi", "Cooperative market order"],
  SHIPMENT: ["Pengiriman koperasi", "Cooperative shipment"],
  GOVERNANCE_PROPOSAL: ["Usulan pembangunan", "Development proposal"],
  social_trust: ["Kepercayaan sosial", "Social trust"],
  economic_reliability: ["Keandalan ekonomi", "Economic reliability"],
  civic_contribution: ["Kontribusi warga", "Civic contribution"],
  currency: ["Dana", "Funds"],
  commodity: ["Barang", "Goods"],
  labor: ["Tenaga", "Labor"],
  confirmed: ["Tercatat", "Confirmed"],
  running: ["Berlangsung", "Running"],
  verified: ["Terverifikasi", "Verified"],
  refunded: ["Dikembalikan", "Refunded"],
  available: ["Tersedia", "Available"],
  reserved: ["Dicadangkan", "Reserved"],
  transit: ["Dalam perjalanan", "In transit"],
  GRAIN: ["Gabah", "Grain"],
  VEGETABLE: ["Sayuran", "Vegetables"],
  LUMBER: ["Kayu", "Lumber"],
  FOOD: ["Pangan olahan", "Food"],
  TOOLS: ["Peralatan", "Tools"],
  ROAD_UPGRADE: ["Perbaikan jalan", "Road upgrade"],
  IRRIGATION: ["Irigasi", "Irrigation"],
  MARKET_FACILITY: ["Fasilitas pasar", "Market facility"],
  open: ["Terbuka", "Open"],
  filled: ["Terpenuhi", "Filled"],
  resolved: ["Ditinjau", "Resolved"],
};
const newsLabels: Record<string, [string, string]> = {
  "social.activated": [
    "Ruang komunitas mulai dibuka",
    "Community spaces opened",
  ],
  "social.organization.created": [
    "Organisasi warga baru didirikan",
    "A new citizen organization was founded",
  ],
  "social.friend.requested": [
    "Ada permintaan pertemanan",
    "A new friend request",
  ],
  "social.friend.accepted": [
    "Permintaan pertemanan diterima",
    "Friend request accepted",
  ],
  "social.event.completed": [
    "Kegiatan bersama selesai",
    "Community event completed",
  ],
  "governance.election.certified": [
    "Hasil pemilihan desa disahkan",
    "Village election certified",
  ],
  "governance.project.completed": [
    "Pembangunan publik selesai",
    "Public project completed",
  ],
  WORLD_TICK_COMMITTED: [
    "Dunia memasuki tick berikutnya",
    "The world enters its next tick",
  ],
  WORK_COMPLETED: ["Pekerjaan selesai", "Work completed"],
  PRODUCTION_COMPLETED: [
    "Produksi wilayah selesai",
    "Regional production completed",
  ],
  MARKET_TRADE: ["Perdagangan pasar tercatat", "Market trade recorded"],
  SHIPMENT_DELIVERED: ["Pengiriman tiba", "Shipment delivered"],
};
type Action = (
  path: string,
  body?: unknown,
) => Promise<Record<string, unknown> | null>;
type Shared = {
  en: boolean;
  tr: (a: string, b: string) => string;
  label: (k: string) => string;
  n: (v: number) => string;
  date: (v: string) => string;
  action: Action;
  disabled: boolean;
  view: SocialView;
  connectionPending: ConnectionPending | null;
};
const submit = (e: FormEvent<HTMLFormElement>, fn: (d: FormData) => void) => {
  e.preventDefault();
  fn(new FormData(e.currentTarget));
};

export function CommunityDashboard() {
  const nusa = useNusa();
  const { locale, setLocale } = nusa;
  const query = useSearchParams();
  const [view, setView] = useState<SocialView | null>(null),
    [state, setState] = useState("loading"),
    [tab, setTab] = useState("neighborhood"),
    [space, setSpace] = useState(""),
    [messages, setMessages] = useState<SocialMessage[]>([]),
    [orgID, setOrgID] = useState(""),
    [org, setOrg] = useState<OrganizationDetail | null>(null),
    [busy, setBusy] = useState(false),
    [notice, setNotice] = useState(""),
    [error, setError] = useState(false),
    [live, setLive] = useState(false),
    [connectionPending, setConnectionPending] = useState<ConnectionPending | null>(null);
  const feedbackRef = useActionFeedback(notice);
  useEffect(() => {
    const t = query.get("tab");
    if (
      t &&
      [
        "neighborhood",
        "organizations",
        "events",
        "people",
        "messages",
      ].includes(t)
    )
      setTab(t);
    const o = query.get("organization");
    if (o && /^[0-9a-f-]{36}$/.test(o)) setOrgID(o);
  }, [query]);
  useEffect(() => {
    if (!view) return;
    const regionName = nusa.economy?.regions.find(
      (r) => r.id === nusa.region,
    )?.name;
    const p = view.profile[0];
    const room =
      nusa.region === p?.region_id
        ? view.spaces.find(
            (s) => s.kind === "neighborhood" && s.name === p.rt_name,
          )
        : view.spaces.find((s) => s.kind === "region" && s.name === regionName);
    if (room) setSpace(room.id);
  }, [nusa.region, view?.actor_id]);
  usePageAnchor(state + ":" + tab);
  const rootSeq = useRef(0),
    messageSeq = useRef(0),
    orgSeq = useRef(0),
    selectedOrg = useRef(""),
    selectedSpace = useRef(""),
    actionBusy = useRef(false),
    offset = useRef(0),
    rootAbort = useRef<AbortController | null>(null);
  const en = locale === "en",
    tr = (a: string, b: string) => (en ? b : a),
    label = (k: string) => vocabulary[k]?.[en ? 1 : 0] || k,
    n = (v: number) => new Intl.NumberFormat(en ? "en-US" : "id-ID").format(v),
    date = (v: string) =>
      new Date(v).toLocaleString(en ? "en-GB" : "id-ID", {
        day: "2-digit",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      });
  const load = useCallback(async (fresh = false) => {
    if (rootAbort.current && !rootAbort.current.signal.aborted && !fresh) return;
    rootAbort.current?.abort();
    const controller = new AbortController();
    rootAbort.current = controller;
    const seq = ++rootSeq.current;
    try {
      const r = await gameFetch("/v1/social", { cache: "no-store", signal: controller.signal });
      if (r.status === 401 || r.status === 403) {
        if (seq === rootSeq.current) {
          setView(null);
          setOrg(null);
          setOrgID("");
          setSpace("");
          setMessages([]);
          setState("anonymous");
        }
        return;
      }
      if (!r.ok) throw Error();
      const data: SocialView = await r.json();
      if (seq === rootSeq.current) {
        setView(data);
        offset.current = Date.parse(data.server_now) - Date.now();
        setState("ready");
        setSpace((old) =>
          data.spaces.some((s) => s.id === old)
            ? old
            : data.spaces.find(
                (s) =>
                  s.kind === "neighborhood" &&
                  s.name === data.profile[0]?.rt_name,
              )?.id ||
              data.spaces[0]?.id ||
              "",
        );
      }
    } catch {
      if (!controller.signal.aborted && seq === rootSeq.current) setState("offline");
    } finally {
      if (rootAbort.current === controller) rootAbort.current = null;
    }
  }, []);
  const loadMessages = useCallback(async (sid: string) => {
    if (!sid || sid !== selectedSpace.current) return;
    const seq = ++messageSeq.current;
    try {
      const r = await gameFetch(`/v1/social/spaces/${sid}/messages`, {
        cache: "no-store",
      });
      if (!r.ok) {
        if (seq === messageSeq.current) setMessages([]);
        return;
      }
      const m: SocialMessage[] = await r.json();
      if (seq === messageSeq.current) setMessages(m);
    } catch {}
  }, []);
  async function loadOrg(id: string) {
    if (id !== selectedOrg.current) return;
    const seq = ++orgSeq.current;
    try {
      const r = await gameFetch(`/v1/social/organizations/${id}`, {
        cache: "no-store",
      });
      if (!r.ok) {
        if (seq === orgSeq.current) setOrg(null);
        return;
      }
      const data = await r.json();
      if (seq === orgSeq.current && id === selectedOrg.current) setOrg(data);
    } catch {
      if (seq === orgSeq.current) setOrg(null);
    }
  }
  useEffect(() => {
    const refresh = () => void load();
    window.addEventListener("nusa:refresh", refresh);
    return () => window.removeEventListener("nusa:refresh", refresh);
  }, [load]);

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), 10000);
    return () => {
      rootSeq.current++;
      rootAbort.current?.abort();
      rootAbort.current = null;
      clearInterval(id);
    };
  }, [load]);
  useEffect(() => {
    selectedSpace.current = space;
    messageSeq.current++;
    setMessages([]);
    setLive(false);
    if (!space || !view?.actor_id || !["neighborhood", "messages"].includes(tab)) return;
    void loadMessages(space);
    if (nusa.economy?.identity_provider === "supabase") {
      const changed = () => void loadMessages(space);
      const poll = setInterval(changed, 5000);
      window.addEventListener("nusa:changed", changed);
      return () => { clearInterval(poll); window.removeEventListener("nusa:changed", changed); };
    }
    let last = -1;
    const source = new EventSource(`/v1/social/spaces/${space}/stream`);
    source.onopen = () => setLive(true);
    source.addEventListener("messages", (e) => {
      const data = JSON.parse((e as MessageEvent).data);
      if (data.sequence !== last) {
        last = data.sequence;
        void loadMessages(space);
      }
    });
    source.addEventListener("access.revoked", () => {
      source.close();
      messageSeq.current++;
      setMessages([]);
      setLive(false);
      void load();
    });
    source.onerror = () => setLive(false);
    return () => source.close();
  }, [space, view?.actor_id, tab, load, loadMessages]);
  useEffect(() => {
    selectedOrg.current = orgID;
    orgSeq.current++;
    setOrg(null);
    if (!orgID || tab !== "organizations") return;
    void loadOrg(orgID);
    const timer = setInterval(() => void loadOrg(orgID), 5000);
    return () => {
      orgSeq.current++;
      clearInterval(timer);
    };
  }, [orgID, tab]);
  async function action(path: string, body: unknown = {}) {
    if (actionBusy.current || state !== "ready") return null;
    actionBusy.current = true;
    setBusy(true);
    setNotice("");
    const connection = isConnectionAction(path);
    const target = body && typeof body === "object" && "target_id" in body ? String(body.target_id) : "";
    setConnectionPending(connection ? { path, target_id: target } : null);
    try {
      let data: Record<string, any>;
      let ok = true;
      try {
        data = (await nusa.mutate(`/v1/social/${path}`, body, { refresh: connection ? "none" : "all" })) as Record<
          string,
          any
        >;
      } catch (err) {
        data = {
          error: err instanceof Error ? err.message : "connection_unavailable",
        };
        ok = false;
      }
      if (!ok) {
        const errors: Record<string, [string, string]> = {
          insufficient_energy: [
            "Energi belum cukup; tunggu pemulihan.",
            "Insufficient energy; wait for recovery.",
          ],
          unconfirmed_action: [
            "Periksa tindakan sebelumnya melalui pemberitahuan di atas.",
            "Check the previous action using the notice above.",
          ],
          forbidden: [
            "Kewenangan, domisili, atau aturan privasi tidak mengizinkan tindakan ini.",
            "Your role, residency or privacy rules do not permit this action.",
          ],
          state_conflict: [
            "Tahap kegiatan, syarat anggota, atau batas waktu berubah. Data diperbarui.",
            "An activity phase, membership requirement or deadline has changed. The view has been refreshed.",
          ],
          insufficient_funds: [
            "Saldo yang tersedia belum mencukupi.",
            "Available funds are insufficient.",
          ],
          insufficient_available_stock: [
            "Barang tersedia di wilayah ini belum mencukupi.",
            "Available inventory in this region is insufficient.",
          ],
          already_recorded: [
            "Tindakan ini sudah tercatat.",
            "This action is already recorded.",
          ],
          rate_limited: [
            "Batas aktivitas tercapai. Coba lagi sebentar.",
            "Activity limit reached. Try again shortly.",
          ],
          invalid_request: [
            "Periksa isian, jumlah, dan jadwal yang diizinkan.",
            "Check your inputs, quantities and the allowed schedule.",
          ],
        };
        throw Error(
          errors[data.error]?.[en ? 1 : 0] ||
            tr(
              "Tindakan belum berhasil. Periksa koneksi dan coba lagi.",
              "The action could not be completed. Check your connection and retry.",
            ),
        );
      }
      setError(false);
      setNotice(
        tr("Tindakan berhasil dicatat.", "Your action has been recorded."),
      );
      if (connection) {
        // Cancel older snapshots before applying the acknowledged result. The
        // follow-up GET runs independently, without holding the action buttons.
        rootSeq.current++;
        setView(current => current ? applyConnectionReceipt(current, path, body, data) || current : current);
        void load(true);
        return data;
      }
      await load(true);
      notifyWorldChange();
      if (orgID) await loadOrg(orgID);
      if (space) await loadMessages(space);
      return data;
    } catch (e) {
      setError(true);
      setNotice(
        e instanceof Error
          ? e.message
          : tr("Koneksi terputus.", "Disconnected."),
      );
      return null;
    } finally {
      actionBusy.current = false;
      setBusy(false);
      setConnectionPending(null);
    }
  }
  useEffect(() => {
    if (state !== "ready" || !window.location.hash.startsWith("#event-"))
      return;
    const element = document.getElementById(window.location.hash.slice(1));
    element?.scrollIntoView({ block: "start" });
  }, [state, tab]);
  const p = view?.profile[0],
    indicator = view?.indicators.find((i) => i.region_id === p?.region_id),
    activeOrgs =
      view?.organizations.filter((o) => o.my_status === "active") || [],
    upcoming =
      view?.events.filter(
        (e) =>
          e.can_participate &&
          ["registration", "contribution"].includes(e.status),
      ) || [],
    unread = view?.notifications.filter((n) => !n.read_at).length || 0,
    disabled = busy || state !== "ready";
  const tabs = [
    { key: "neighborhood", id: "Lingkungan", en: "Neighborhood", icon: Leaf },
    {
      key: "organizations",
      id: "Organisasi",
      en: "Organizations",
      icon: Users,
    },
    { key: "events", id: "Kegiatan", en: "Activities", icon: CalendarDays },
    { key: "people", id: "Relasi", en: "Connections", icon: HeartHandshake },
    { key: "messages", id: "Pesan", en: "Messages", icon: Mail },
  ];
  const shared: Shared | null = view
    ? { en, tr, label, n, date, action, disabled, view, connectionPending }
    : null;
  return (
    <div className="app-shell foundation economy governance community">
      <div className="main-shell">
        <main id="community-main" className="page-content f-content">
          {tab === "people" && unread > 0 && (
            <button
              className="button secondary"
              disabled={busy}
              onClick={() => void action("notifications/read")}
            >
              {tr(
                "Tandai notifikasi sudah dibaca",
                "Mark notifications as read",
              )}
            </button>
          )}
          <div className="page-heading">
            <div>
              <div className="eyebrow">
                {tr(
                  "TETANGGA · KOLABORASI · KEPERCAYAAN",
                  "NEIGHBORS · COLLABORATION · TRUST",
                )}
              </div>
              <h1>
                {tr(
                  "Hidup di tengah cerita bersama.",
                  "Life is better, together.",
                )}
              </h1>
              <p>
                {tr(
                  "Kenali warga, bangun komunitas, dan wujudkan perubahan dari lingkunganmu.",
                  "Meet your neighbors, build a community, and make a difference close to home.",
                )}
              </p>
            </div>
            {p && (
              <span className="f-world-stamp">
                <Globe2 size={17} />
                {p.region_name} · {p.rw_name}
              </span>
            )}
          </div>
          {notice && (
            <div
              ref={feedbackRef}
              tabIndex={-1}
              data-action-feedback
              aria-atomic="true"
              className={`g-notice ${error ? "error" : ""}`}
              role={error ? "alert" : "status"}
            >
              {!error && <Check size={17} />}
              <span>{notice}</span>
            </div>
          )}
          {state === "offline" && (
            <div role="alert" className="g-notice error">
              {tr(
                "Snapshot terakhir ditampilkan. Tindakan tersedia setelah koneksi pulih.",
                "Showing the last known state. Actions resume when reconnected.",
              )}
            </div>
          )}
          {!view || !p || !shared ? (
            <section className="g-welcome">
              <Users size={60} />
              <h2>
                {tr("Temukan tempatmu di Nusa.", "Find your place in Nusa.")}
              </h2>
              <p>
                {tr(
                  state === "loading"
                    ? "Menghubungkan ke lingkunganmu…"
                    : "Masuk melalui profil warga untuk membuka lingkungan, relasi, dan kegiatan bersama.",
                  state === "loading"
                    ? "Connecting to your neighborhood…"
                    : "Use your citizen profile to open your neighborhood, connections and community activities.",
                )}
              </p>
              {state === "loading" ? (
                <LoaderCircle className="spin" />
              ) : (
                <Link className="button primary" href="/#start">
                  {tr("Buka profil warga", "Open citizen profile")}
                  <ArrowRight size={16} />
                </Link>
              )}
            </section>
          ) : (
            <>
              <section className="g-hero c-hero">
                <div>
                  <div className="eyebrow">
                    {p.rt_name} · {p.rw_name} · {p.region_name}
                  </div>
                  <h2>
                    {tr(
                      "Dari saling mengenal,\nmenjadi saling menguatkan.",
                      "From familiar faces\nto a stronger community.",
                    )}
                  </h2>
                  <p>
                    {tr(
                      "Satu kegiatan, satu gagasan, satu kontribusi. Di sinilah kehidupan bersama mulai tumbuh.",
                      "A shared activity, an idea, a contribution. This is where a community begins to grow.",
                    )}
                  </p>
                  <button
                    className="button cream"
                    onClick={() => setTab("events")}
                  >
                    {tr("Jelajahi kegiatan", "Explore activities")}
                    <ArrowRight size={16} />
                  </button>
                </div>
                <div className="c-community-art" aria-hidden="true">
                  <div className="c-orbit" />
                  <span className="c-person c-person-one">
                    <Sprout size={26} />
                  </span>
                  <span className="c-person c-person-two">
                    <Store size={27} />
                  </span>
                  <span className="c-person c-person-three">
                    <BookOpen size={26} />
                  </span>
                  <div className="c-art-center">
                    <Users size={65} strokeWidth={1} />
                  </div>
                  <span className="c-art-text">
                    {tr(
                      "BERBEDA PERAN. SATU LINGKUNGAN.",
                      "MANY ROLES. ONE COMMUNITY.",
                    )}
                  </span>
                </div>
                <div className="g-hero-stamp">
                  <ShieldCheck size={15} />
                  {tr(
                    "Kontribusi nyata. Kepercayaan yang tumbuh.",
                    "Real contributions. Trust that grows.",
                  )}
                </div>
              </section>
              <div className="g-stats c-stats">
                <div>
                  <span>
                    <HeartHandshake size={17} />
                    {tr("Relasi warga", "Citizen connections")}
                  </span>
                  <strong>
                    {
                      view.relationships.filter(
                        (r) => r.kind === "friend" || r.kind === "professional",
                      ).length
                    }
                    <small> {tr("relasi", "connections")}</small>
                  </strong>
                  <small>
                    {tr(
                      "Tumbuh melalui persetujuan & kolaborasi",
                      "Built through consent & collaboration",
                    )}
                  </small>
                </div>
                <div>
                  <span>
                    <Users size={17} />
                    {tr("Organisasimu", "Your organizations")}
                  </span>
                  <strong>
                    {activeOrgs.length}
                    <small> {tr("keanggotaan", "memberships")}</small>
                  </strong>
                  <small>
                    {tr(
                      "Setiap peran punya mandat dan batas",
                      "Every role has a mandate and boundaries",
                    )}
                  </small>
                </div>
                <div>
                  <span>
                    <CalendarDays size={17} />
                    {tr("Kesempatan bersama", "Shared opportunities")}
                  </span>
                  <strong>
                    {upcoming.length}
                    <small> {tr("kegiatan", "activities")}</small>
                  </strong>
                  <small>
                    {tr(
                      "Kontribusi asinkron, waktu nyata",
                      "Asynchronous contributions, real time",
                    )}
                  </small>
                </div>
                <div>
                  <span>
                    <Leaf size={17} />
                    {tr("Kerekatan sosial", "Social cohesion")}
                  </span>
                  <strong>
                    {indicator?.social_cohesion ?? 50}
                    <small>/100</small>
                  </strong>
                  <div className="g-meter">
                    <i
                      style={{ width: `${indicator?.social_cohesion ?? 50}%` }}
                    />
                  </div>
                </div>
              </div>
              <div className="c-signals">
                <span>
                  {tr("Partisipasi warga", "Civic participation")}{" "}
                  <b>{indicator?.civic_participation ?? 50}/100</b>
                </span>
                <span>
                  {tr("Kepuasan sosial", "Community satisfaction")}{" "}
                  <b>{indicator?.community_satisfaction ?? 50}/100</b>
                </span>
                <span>
                  {tr("Kepercayaan lokal", "Local trust")}{" "}
                  <b>{indicator?.local_trust ?? 50}/100</b>
                </span>
                <span>
                  <Users size={12} />
                  <b>
                    {n(
                      view.cohorts
                        .filter((c) => c.region_id === p.region_id)
                        .reduce((sum, c) => sum + c.headcount, 0),
                    )}
                  </b>{" "}
                  {tr("warga NPC", "NPC residents")}
                </span>
              </div>
              <div
                className="c-tabs"
                role="tablist"
                aria-label={tr("Ruang komunitas", "Community spaces")}
              >
                {tabs.map((t) => (
                  <button
                    key={t.key}
                    id={`tab-${t.key}`}
                    role="tab"
                    aria-controls={`panel-${t.key}`}
                    aria-selected={tab === t.key}
                    className={tab === t.key ? "active" : ""}
                    onClick={() => {
                      if (
                        t.key === "neighborhood" &&
                        !view.spaces.some(
                          (s) =>
                            s.id === space &&
                            (s.kind === "region" || s.kind === "neighborhood"),
                        )
                      ) {
                        setSpace(
                          view.spaces.find(
                            (s) =>
                              s.kind === "neighborhood" && s.name === p.rt_name,
                          )?.id || "",
                        );
                      }
                      setTab(t.key);
                    }}
                  >
                    <t.icon size={16} />
                    {tr(t.id, t.en)}
                  </button>
                ))}
              </div>
              <div
                role="tabpanel"
                id={`panel-${tab}`}
                aria-labelledby={`tab-${tab}`}
              >
                {(tab === "neighborhood" || tab === "messages") && (
                  <div className="c-main-grid">
                    <section className="g-panel c-feed">
                      <div className="g-section-title">
                        <div>
                          <div className="eyebrow">
                            {tr(
                              "RUANG BERBAGI CERITA",
                              "A SPACE FOR SHARED STORIES",
                            )}
                          </div>
                          <h2>
                            <MessageSquare size={18} />
                            {tab === "messages"
                              ? tr("Percakapanmu", "Your conversations")
                              : tr(
                                  "Kabar dari lingkungan",
                                  "Around the neighborhood",
                                )}
                          </h2>
                        </div>
                        <span className={`g-tag ${live ? "" : "gold"}`}>
                          <i className="c-live-dot" />
                          {live
                            ? tr("Terhubung", "Connected")
                            : tr("Menyambungkan", "Reconnecting")}
                        </span>
                      </div>
                      <label className="c-room-label">
                        {tr("Ruang percakapan", "Conversation space")}
                        <select
                          value={space}
                          onChange={(e) => setSpace(e.target.value)}
                        >
                          {view.spaces
                            .filter(
                              (s) =>
                                tab === "messages" ||
                                s.kind === "region" ||
                                s.kind === "neighborhood",
                            )
                            .map((s) => (
                              <option key={s.id} value={s.id}>
                                {label(s.kind)} · {s.name}
                              </option>
                            ))}
                        </select>
                      </label>
                      <MessageBoard
                        {...shared}
                        messages={messages}
                        space={space}
                      />
                    </section>
                    <aside>
                      <section className="g-panel c-profile-card">
                        <span className="c-profile-avatar">
                          <Sprout size={32} />
                        </span>
                        <div className="eyebrow">
                          {tr("WARGA NUSA", "CITIZEN OF NUSA")}
                        </div>
                        <h2>{p.name}</h2>
                        <p>
                          {p.rt_name} · {p.rw_name} · {p.region_name}
                        </p>
                        {p.bio && <p className="c-bio">{p.bio}</p>}
                        <div className="c-reputation">
                          {view.reputation.map((r) => (
                            <div key={r.dimension}>
                              <span>{label(r.dimension)}</span>
                              <strong>
                                {r.score}
                                <small>/100</small>
                              </strong>
                              <div className="g-meter">
                                <i style={{ width: `${r.score}%` }} />
                              </div>
                            </div>
                          ))}
                        </div>
                        <p className="g-note">
                          {tr(
                            "Reputasi berasal dari pekerjaan dan kontribusi terverifikasi. Follower dan transfer berulang tidak memberi poin.",
                            "Reputation comes from verified work and contributions. Followers and repeated transfers do not earn points.",
                          )}
                        </p>
                        <button
                          className="text-button"
                          onClick={() => setTab("people")}
                        >
                          {tr("Lihat jejak sosial", "View your social record")}
                          <ArrowRight size={14} />
                        </button>
                      </section>
                      <section className="g-panel">
                        <div className="g-section-title">
                          <h2>
                            <CalendarDays size={17} />
                            {tr("Kegiatan mendatang", "Coming together")}
                          </h2>
                        </div>
                        {upcoming.slice(0, 3).map((e) => (
                          <button
                            key={e.id}
                            className="c-upcoming"
                            onClick={() => setTab("events")}
                          >
                            <span className="c-calendar-icon">
                              <CalendarDays size={19} />
                            </span>
                            <span>
                              <strong>{e.title}</strong>
                              <small>
                                {date(e.starts_at)} · {e.participant_count}/
                                {e.capacity} {tr("peserta", "participants")}
                              </small>
                            </span>
                            <ChevronRight size={15} />
                          </button>
                        ))}
                        {!upcoming.length && (
                          <p className="g-note">
                            {tr(
                              "Belum ada kegiatan terbuka. Mulai dengan mengajak lingkunganmu berkumpul.",
                              "No open activities yet. Start by bringing your neighborhood together.",
                            )}
                          </p>
                        )}
                        <button
                          className="text-button"
                          onClick={() => setTab("events")}
                        >
                          {tr("Lihat semua kegiatan", "Browse activities")}
                          <ArrowRight size={14} />
                        </button>
                      </section>
                    </aside>
                  </div>
                )}
                {tab === "organizations" && (
                  <Organizations
                    {...shared}
                    selected={orgID}
                    detail={org}
                    select={setOrgID}
                    openChat={(sid) => {
                      setSpace(sid);
                      setTab("messages");
                    }}
                  />
                )}
                {tab === "events" && (
                  <Activities
                    {...shared}
                    serverNow={() => Date.now() + offset.current}
                  />
                )}
                {tab === "people" && (
                  <Connections
                    {...shared}
                    openChat={(sid) => {
                      setSpace(sid);
                      setTab("messages");
                    }}
                  />
                )}
              </div>
              {tab === "neighborhood" && (
                <div className="g-two">
                  <section className="g-panel">
                    <div className="g-section-title">
                      <h2>
                        <Users size={18} />
                        {tr(
                          "Bergerak bersama organisasi",
                          "Find a shared purpose",
                        )}
                      </h2>
                      <button
                        className="text-button"
                        onClick={() => setTab("organizations")}
                      >
                        {tr("Jelajahi", "Explore")}
                        <ArrowRight size={14} />
                      </button>
                    </div>
                    {view.organizations.slice(0, 2).map((o) => (
                      <button
                        className="c-compact-org"
                        key={o.id}
                        onClick={() => {
                          setOrgID(o.id);
                          setTab("organizations");
                        }}
                      >
                        <span className="c-org-icon">
                          {o.organization_type === "cooperative" ? (
                            <Sprout size={23} />
                          ) : (
                            <Users size={23} />
                          )}
                        </span>
                        <span>
                          <strong>{o.name}</strong>
                          <small>
                            {label(o.organization_type)} · {o.member_count}/
                            {o.capacity} {tr("anggota", "members")}
                          </small>
                        </span>
                        <span className="g-tag">{label(o.status)}</span>
                      </button>
                    ))}
                    {!view.organizations.length && (
                      <div className="g-empty">
                        <Users size={30} />
                        <p>
                          {tr(
                            "Belum ada organisasi di dunia ini. Bentuk kelompok pertamamu dengan tujuan yang jelas.",
                            "No organizations yet. Create the first group around a shared purpose.",
                          )}
                        </p>
                      </div>
                    )}
                  </section>
                  <section className="g-panel">
                    <div className="g-section-title">
                      <h2>
                        <BookOpen size={18} />
                        {tr("Berita sistem", "World news")}
                      </h2>
                      <span className="g-tag">
                        {tr("Terverifikasi", "Verified source")}
                      </span>
                    </div>
                    {view.news.slice(0, 5).map((item) => (
                      <div className="c-news" key={item.event_id}>
                        <span className="g-audit-dot" />
                        <div>
                          <strong>
                            {newsLabels[item.event_type]?.[en ? 1 : 0] ||
                              tr(
                                "Peristiwa dunia tercatat",
                                "A world event was recorded",
                              )}
                          </strong>
                          <small>{date(item.published_at)}</small>
                        </div>
                      </div>
                    ))}
                    <p className="g-note">
                      {tr(
                        "Berita sistem berasal dari kejadian yang tercatat. Diskusi warga selalu ditandai sebagai konten pemain.",
                        "System news comes from recorded world events. Citizen discussions are always marked as player content.",
                      )}
                    </p>
                  </section>
                </div>
              )}
            </>
          )}
        </main>
      </div>
    </div>
  );
}

function MessageBoard({
  tr,
  en,
  label,
  date,
  action,
  disabled,
  view,
  messages,
  space,
}: Shared & { messages: SocialMessage[]; space: string }) {
  const currentRoom = view.spaces.find((room) => room.id === space);
  const canPost =
    !!currentRoom &&
    (currentRoom.kind !== "region" ||
      currentRoom.name === view.profile[0]?.region_name);
  const [translations, setTranslations] = useState<
    Record<string, { text: string; status: string }>
  >({});
  return (
    <>
      <form
        className="c-compose"
        onSubmit={(e) => {
          if (!canPost) {
            e.preventDefault();
            return;
          }
          const form = e.currentTarget;
          submit(e, (d) => {
            void action(`spaces/${space}/messages`, {
              body: d.get("body"),
              locale: d.get("locale"),
            }).then((v) => {
              if (v) form.reset();
            });
          });
        }}
      >
        <label>
          {tr("Bagikan kabar atau gagasan", "Share an update or an idea")}
          <textarea
            disabled={disabled || !canPost}
            name="body"
            maxLength={2000}
            required
            placeholder={tr(
              "Apa yang sedang terjadi di lingkunganmu?",
              "What is happening in your community?",
            )}
          />
        </label>
        <div className="g-row">
          <label className="c-language">
            <Globe2 size={13} />
            <select
              name="locale"
              aria-label={tr("Bahasa pesan asli", "Original message language")}
              defaultValue={en ? "en-US" : "id-ID"}
            >
              <option value="id-ID">Indonesia</option>
              <option value="en-US">English</option>
            </select>
          </label>
          <button
            className="button primary small-button"
            disabled={disabled || !space || !canPost}
          >
            {tr("Kirim pesan", "Post message")}
            <ArrowRight size={14} />
          </button>
        </div>
        <small>
          {tr(
            "Konten warga · teks asli disimpan · batas 6 pesan per menit",
            "Citizen content · original text preserved · 6 messages per minute",
          )}
        </small>
        {!canPost && (
          <p className="g-note">
            {tr(
              "Kamu sedang mengunjungi wilayah lain. Kabar wilayah dapat dibaca; hanya warga setempat yang dapat menulis.",
              "You are visiting another region. You may read its feed; only residents can post.",
            )}
          </p>
        )}
      </form>
      <div className="c-messages">
        {!messages.length && (
          <div className="g-empty">
            <MessageSquare size={33} />
            <h3>
              {tr("Sapa tetanggamu lebih dulu.", "Be the first to say hello.")}
            </h3>
            <p>
              {tr(
                "Belum ada pesan di ruang ini. Mulai percakapan yang membuat warga merasa diterima.",
                "No messages here yet. Start a conversation that makes everyone feel welcome.",
              )}
            </p>
          </div>
        )}
        {messages
          .slice()
          .reverse()
          .map((m) => (
            <article key={m.id} className="c-message">
              <div className="c-message-header">
                <span className="c-letter-avatar">
                  {m.author_name.slice(0, 1)}
                </span>
                <div>
                  <strong>{m.author_name}</strong>
                  <small>
                    {date(m.created_at)} · {m.locale === "id-ID" ? "ID" : "EN"}{" "}
                    · {tr("Warga", "Citizen")}
                  </small>
                </div>
                {m.author_id === view.actor_id && (
                  <span className="g-tag">{tr("Kamu", "You")}</span>
                )}
              </div>
              <p className="c-message-body">{m.body}</p>
              {translations[m.id] && (
                <div className="c-translation">
                  <small>
                    {tr("Terjemahan penulis", "Author translation")}
                  </small>
                  <p>
                    {translations[m.id].text ||
                      tr(
                        "Penulis belum menyediakan terjemahan bahasa ini. Teks asli tetap ditampilkan.",
                        "The author has not supplied this translation. The original is preserved above.",
                      )}
                  </p>
                </div>
              )}
              <div className="c-message-tools">
                <button
                  className="text-button"
                  disabled={disabled}
                  onClick={() =>
                    void action(`messages/${m.id}/translations`, {
                      locale: en ? "en-US" : "id-ID",
                      body: "",
                    }).then((v) => {
                      if (v)
                        setTranslations((old) => ({
                          ...old,
                          [m.id]: {
                            text: String(v.translation || ""),
                            status: String(v.status),
                          },
                        }));
                    })
                  }
                >
                  <Globe2 size={12} />
                  {tr("Terjemahan", "Translate")}
                </button>
                {m.author_id === view.actor_id ? (
                  <details>
                    <summary>
                      {tr("Tambahkan terjemahan", "Add a translation")}
                    </summary>
                    <form
                      onSubmit={(e) =>
                        submit(
                          e,
                          (d) =>
                            void action(`messages/${m.id}/translations`, {
                              locale: d.get("locale"),
                              body: d.get("body"),
                            }),
                        )
                      }
                    >
                      <label>
                        {tr("Bahasa tujuan", "Target language")}
                        <select name="locale">
                          <option
                            value={m.locale === "id-ID" ? "en-US" : "id-ID"}
                          >
                            {m.locale === "id-ID" ? "English" : "Indonesia"}
                          </option>
                        </select>
                      </label>
                      <label>
                        {tr("Terjemahan olehmu", "Your translation")}
                        <textarea name="body" required maxLength={4000} />
                      </label>
                      <button
                        className="button secondary small-button"
                        disabled={disabled}
                      >
                        {tr("Simpan terjemahan", "Save translation")}
                      </button>
                    </form>
                  </details>
                ) : (
                  <details>
                    <summary>{tr("Laporkan", "Report")}</summary>
                    <form
                      onSubmit={(e) =>
                        submit(
                          e,
                          (d) =>
                            void action("reports", {
                              message_id: m.id,
                              reason: d.get("reason"),
                            }),
                        )
                      }
                    >
                      <label>
                        {tr("Alasan laporan", "Report reason")}
                        <textarea
                          name="reason"
                          minLength={3}
                          maxLength={500}
                          required
                        />
                      </label>
                      <button
                        className="button secondary small-button"
                        disabled={disabled}
                      >
                        {tr("Kirim laporan", "Submit report")}
                      </button>
                    </form>
                  </details>
                )}
              </div>
            </article>
          ))}
      </div>
    </>
  );
}

function Organizations(
  props: Shared & {
    selected: string;
    detail: OrganizationDetail | null;
    select: (id: string) => void;
    openChat: (id: string) => void;
  },
) {
  const {
    tr,
    label,
    n,
    date,
    view,
    action,
    disabled,
    selected,
    detail,
    select,
    openChat,
  } = props;
  const [kind, setKind] = useState("APPOINT"),
    [depositType, setDepositType] = useState("currency"),
    [createType, setCreateType] = useState("cooperative");
  useEffect(() => setKind("APPOINT"), [selected]);
  const o = view.organizations.find((o) => o.id === selected);
  const members = detail?.members?.filter((m) => m.status === "active") || [];
  const payees = [
    ...new Map(
      [
        ...view.people.map((p) => ({ id: p.id, name: p.name })),
        ...members.map((m) => ({ id: m.member_actor_id, name: m.name })),
      ].map((p) => [p.id, p]),
    ).values(),
  ].filter((p) => p.id !== view.actor_id);
  return (
    <>
      <section className="g-panel">
        <div className="g-section-title">
          <div>
            <div className="eyebrow">
              {tr(
                "TUJUAN BERSAMA, PERAN YANG JELAS",
                "SHARED PURPOSE, CLEAR RESPONSIBILITIES",
              )}
            </div>
            <h2>
              <Users size={19} />
              {tr("Organisasi warga", "Citizen organizations")}
            </h2>
          </div>
          <span className="g-tag">
            {view.rules.minimum_members}{" "}
            {tr("warga untuk aktivasi", "citizens to activate")}
          </span>
        </div>
        <div className="c-org-grid">
          {view.organizations.map((org) => (
            <article
              className={`c-org-card ${selected === org.id ? "selected" : ""}`}
              key={org.id}
            >
              <div className="g-row">
                <span className="c-org-icon">
                  {org.organization_type === "cooperative" ? (
                    <Sprout size={25} />
                  ) : (
                    <Users size={25} />
                  )}
                </span>
                <span className="g-tag">{label(org.status)}</span>
              </div>
              <h3>{org.name}</h3>
              <small>
                {label(org.organization_type)} · {org.region_name}
              </small>
              <p>
                {org.description ||
                  tr(
                    "Wadah bagi warga untuk bergerak bersama.",
                    "A shared home for citizen collaboration.",
                  )}
              </p>
              <div className="g-meter">
                <i
                  style={{
                    width: `${Math.min(100, (org.member_count / view.rules.minimum_members) * 100)}%`,
                  }}
                />
              </div>
              <div className="g-row">
                <small>
                  {org.member_count}/{org.capacity} {tr("anggota", "members")}
                  {org.my_role ? ` · ${label(org.my_role)}` : ""}
                </small>
                {org.my_status === "active" ? (
                  <button
                    className="text-button"
                    onClick={() => select(org.id)}
                  >
                    {tr("Kelola", "Open")}
                    <ArrowRight size={13} />
                  </button>
                ) : org.my_status === "pending" ? (
                  <span className="g-tag">{tr("Menunggu", "Pending")}</span>
                ) : (
                  <button
                    disabled={disabled}
                    className="button secondary small-button"
                    onClick={() => void action(`organizations/${org.id}/join`)}
                  >
                    {tr("Gabung", "Join")}
                  </button>
                )}
              </div>
            </article>
          ))}
        </div>
        {!view.organizations.length && (
          <div className="g-empty">
            <Users size={35} />
            <h3>
              {tr(
                "Temukan tujuan, bentuk kelompokmu.",
                "Find a purpose. Start your group.",
              )}
            </h3>
            <p>
              {tr(
                "Komunitas, koperasi, asosiasi profesi, serta pendidikan dan budaya berbagi dunia yang sama.",
                "Community groups, cooperatives, professional associations and cultural groups share the same world.",
              )}
            </p>
          </div>
        )}
        <details className="g-details c-create">
          <summary>
            <span>
              <Plus size={14} />{" "}
              {tr("Dirikan organisasi", "Create an organization")}
            </span>
            <ArrowRight size={14} />
          </summary>
          <form
            onSubmit={(e) =>
              submit(
                e,
                (d) =>
                  void action("organizations", {
                    name: d.get("name"),
                    description: d.get("description"),
                    organization_type: createType,
                    scope: d.get("scope"),
                    capacity: Number(d.get("capacity")),
                  }).then((v) => {
                    if (v && typeof v.id === "string") select(v.id);
                  }),
              )
            }
          >
            <div className="g-form-pair">
              <label>
                {tr("Nama organisasi", "Organization name")}
                <input
                  name="name"
                  minLength={3}
                  maxLength={80}
                  required
                  placeholder={tr(
                    "Koperasi Tani Sumberjati",
                    "Sumberjati Farmers Cooperative",
                  )}
                />
              </label>
              <label>
                {tr("Jenis organisasi", "Organization type")}
                <select
                  value={createType}
                  onChange={(e) => setCreateType(e.target.value)}
                >
                  {[
                    "cooperative",
                    "community",
                    "professional",
                    "education_culture",
                  ].map((k) => (
                    <option key={k} value={k}>
                      {label(k)}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label>
              {tr("Tujuan bersama", "Shared purpose")}
              <textarea
                name="description"
                maxLength={1000}
                placeholder={tr(
                  "Apa yang ingin kalian bangun bersama?",
                  "What would you like to build together?",
                )}
              />
            </label>
            <div className="g-form-pair">
              <label>
                {tr("Cakupan anggota", "Membership scope")}
                <select name="scope">
                  <option value="region">
                    {tr(
                      "Warga satu desa/kelurahan",
                      "Residents of this region",
                    )}
                  </option>
                  {createType !== "community" && (
                    <option value="world">
                      {tr("Terbuka lintas wilayah", "Open across regions")}
                    </option>
                  )}
                </select>
              </label>
              <label>
                {tr("Kapasitas anggota", "Member capacity")}
                <input
                  type="number"
                  name="capacity"
                  min={3}
                  max={50}
                  defaultValue={20}
                  required
                />
              </label>
            </div>
            <p className="g-note">
              {tr(
                "Aktivasi memerlukan tiga karakter warga. Ketua awal mendapat mandat 90 hari; pengurus berikutnya dipilih melalui keputusan anggota. Kas selalu terpisah dari dompet pengurus.",
                "Activation requires three citizen characters. The initial chair serves a 90-day mandate; subsequent officers are chosen through member decisions. Funds always remain separate from officer wallets.",
              )}
            </p>
            <button className="button primary" disabled={disabled}>
              {tr("Buat organisasi", "Create organization")}
              <ArrowRight size={15} />
            </button>
          </form>
        </details>
      </section>
      {selected && detail?.member && o && (
        <section className="g-panel c-organization-detail">
          <div className="g-section-title">
            <div>
              <div className="eyebrow">
                {label(o.organization_type)} ·{" "}
                {tr("RUANG ANGGOTA", "MEMBERS’ SPACE")}
              </div>
              <h2>{o.name}</h2>
            </div>
            <button
              className="button secondary small-button"
              onClick={() => openChat(detail.space_id)}
            >
              <MessageSquare size={14} />
              {tr("Diskusi anggota", "Member discussion")}
            </button>
          </div>
          {o.status === "registration" && (
            <div className="c-provisional">
              <Users size={23} />
              <div>
                <strong>
                  {tr(
                    "Organisasi sedang menghimpun anggota.",
                    "Your organization is gathering its members.",
                  )}
                </strong>
                <p>
                  {o.member_count}/{view.rules.minimum_members}{" "}
                  {tr(
                    "warga disetujui. Transaksi dan mandat bersama dibuka setelah syarat aktivasi terpenuhi.",
                    "approved citizens. Financial mandates open after activation requirements are met.",
                  )}
                </p>
              </div>
            </div>
          )}
          <div className="c-org-summary">
            <div>
              <small>{tr("Kas tersedia", "Available treasury")}</small>
              <strong>
                {n(detail.cash_minor)} <span>NUS</span>
              </strong>
            </div>
            <div>
              <small>{tr("Dana dicadangkan", "Funds in escrow")}</small>
              <strong>
                {n(detail.escrow_minor)} <span>NUS</span>
              </strong>
            </div>
            <div>
              <small>{tr("Keanggotaan aktif", "Active members")}</small>
              <strong>
                {members.length}
                <span> / {o.capacity}</span>
              </strong>
            </div>
          </div>
          <div className="g-two">
            <div>
              <h3 className="c-subheading">
                {tr("Anggota & pengurus", "Members & officers")}
              </h3>
              {detail.members.map((m) => (
                <div className="g-office" key={m.member_actor_id}>
                  <span className="g-initial">{m.name.slice(0, 1)}</span>
                  <div>
                    <strong>
                      {m.name}
                      {m.member_actor_id === view.actor_id
                        ? ` · ${tr("Kamu", "You")}`
                        : ""}
                    </strong>
                    <small>
                      {m.status === "active"
                        ? label(m.member_role)
                        : label(m.status)}
                      {m.role_ends_at ? ` · ${date(m.role_ends_at)}` : ""}
                    </small>
                  </div>
                  {detail.can_manage && m.status === "pending" && (
                    <button
                      className="button secondary small-button"
                      disabled={disabled}
                      onClick={() =>
                        void action(
                          `organizations/${o.id}/members/${m.member_actor_id}/approve`,
                        )
                      }
                    >
                      {tr("Setujui", "Approve")}
                    </button>
                  )}
                  {detail.can_manage &&
                    m.status === "active" &&
                    m.member_actor_id !== view.actor_id &&
                    m.member_role !== "chairperson" && (
                      <button
                        className="text-button"
                        disabled={disabled}
                        onClick={() =>
                          void action(
                            `organizations/${o.id}/members/${m.member_actor_id}/remove`,
                          )
                        }
                      >
                        {tr("Keluarkan", "Remove")}
                      </button>
                    )}
                </div>
              ))}
              <button
                className="text-button c-leave"
                disabled={disabled}
                onClick={() =>
                  void action(`organizations/${o.id}/leave`).then(() =>
                    select(""),
                  )
                }
              >
                {tr("Keluar dari organisasi", "Leave organization")}
              </button>
            </div>
            <div>
              <h3 className="c-subheading">
                {tr("Kontribusi anggota", "Member contributions")}
              </h3>
              {o.status === "active" ? (
                <form
                  onSubmit={(e) =>
                    submit(
                      e,
                      (d) =>
                        void action(`organizations/${o.id}/contributions`, {
                          source_actor_id:
                            depositType === "currency" ? "" : d.get("source"),
                          commodity:
                            depositType === "currency"
                              ? ""
                              : d.get("commodity"),
                          quantity: Number(d.get("quantity")),
                        }),
                    )
                  }
                >
                  <label>
                    {tr("Jenis kontribusi", "Contribution type")}
                    <select
                      value={depositType}
                      onChange={(e) => setDepositType(e.target.value)}
                    >
                      <option value="currency">
                        {tr("Modal / dana", "Capital / funds")}
                      </option>
                      {o.organization_type === "cooperative" && (
                        <option value="commodity">
                          {tr(
                            "Barang ke gudang koperasi",
                            "Goods for the cooperative",
                          )}
                        </option>
                      )}
                    </select>
                  </label>
                  {depositType === "commodity" && (
                    <div className="g-form-pair">
                      <label>
                        {tr("Sumber barang", "Inventory source")}
                        <select name="source">
                          <option value={view.actor_id}>
                            {tr("Inventoriku", "My inventory")}
                          </option>
                          {view.owned_businesses
                            .filter((b) => b.region_id === o.home_region_id)
                            .map((b) => (
                              <option key={b.id} value={b.id}>
                                {b.name}
                              </option>
                            ))}
                        </select>
                      </label>
                      <label>
                        {tr("Komoditas", "Commodity")}
                        <select name="commodity">
                          {[
                            "GRAIN",
                            "VEGETABLE",
                            "LUMBER",
                            "FOOD",
                            "TOOLS",
                          ].map((k) => (
                            <option key={k} value={k}>
                              {label(k)}
                            </option>
                          ))}
                        </select>
                      </label>
                    </div>
                  )}
                  <label>
                    {depositType === "currency"
                      ? tr("Jumlah dana (NUS)", "Amount (NUS)")
                      : tr("Jumlah unit", "Quantity")}
                    <input
                      name="quantity"
                      type="number"
                      required
                      min={1}
                      max={depositType === "currency" ? 1000000 : 1000}
                      defaultValue={depositType === "currency" ? 100 : 1}
                    />
                  </label>
                  <p className="g-note">
                    {tr("Dompet pribadi", "Personal wallet")}:{" "}
                    {n(view.wallet_minor || 0)} NUS.{" "}
                    {tr(
                      "Kontribusi menjadi aset organisasi; pengeluaran memerlukan mandat anggota.",
                      "Contributions become organization assets; spending requires a member mandate.",
                    )}
                  </p>
                  <button className="button secondary" disabled={disabled}>
                    {tr("Catat kontribusi", "Contribute")}
                    <ArrowRight size={14} />
                  </button>
                </form>
              ) : (
                <p className="g-note">
                  {tr(
                    "Modal dan gudang dibuka setelah organisasi aktif. Tidak ada dana anggota yang diperlukan untuk mengumpulkan tiga pendiri awal.",
                    "Capital and inventory open after activation. No member funds are required to gather the initial three citizens.",
                  )}
                </p>
              )}
            </div>
          </div>
          <div className="g-details">
            <h3 className="c-subheading">
              {tr("Keputusan & mandat anggota", "Member decisions & mandates")}
            </h3>
            <p className="g-note">
              {tr(
                "Satu anggota, satu suara. Mandat memerlukan dua suara setuju dan mayoritas daftar pemilih. Pembayaran dilakukan bendahara yang berbeda dari pengusul serta penerima manfaat.",
                "One member, one vote. A mandate needs two approvals and a majority of its voter roll. A treasurer distinct from the proposer and beneficiary executes payments.",
              )}
            </p>
            {detail.decisions.map((d) => (
              <article className="c-decision" key={d.id}>
                <div className="g-row">
                  <strong>{label(d.kind)}</strong>
                  <span className="g-tag">{label(d.status)}</span>
                </div>
                <p>
                  {d.kind === "APPOINT"
                    ? `${members.find((m) => m.member_actor_id === d.parameters.member_id)?.name || tr("Anggota", "Member")} · ${label(String(d.parameters.role))}`
                    : d.kind === "SPEND"
                      ? `${payees.find((p) => p.id === d.parameters.payee_id)?.name || tr("Penerima", "Recipient")} · ${n(Number(d.parameters.amount_minor))} NUS`
                      : d.kind === "MARKET_ORDER"
                        ? `${d.parameters.side === "buy" ? tr("Beli", "Buy") : tr("Jual", "Sell")} ${d.parameters.quantity} ${label(String(d.parameters.commodity))} · ${n(Number(d.parameters.price_minor))} NUS`
                        : d.kind === "GOVERNANCE_PROPOSAL"
                          ? label(String(d.parameters.template_code))
                          : `${d.parameters.quantity} ${label(String(d.parameters.commodity))}`}
                </p>
                <small>
                  {d.yes_votes}/{d.eligible_voters} {tr("setuju", "approve")} ·{" "}
                  {tr("Batas suara", "Vote closes")} {date(d.closes_at)}
                </small>
                <div className="g-actions">
                  {d.status === "voting" && d.eligible && !d.voted && (
                    <>
                      <button
                        className="button secondary small-button"
                        disabled={disabled}
                        onClick={() =>
                          void action(`decisions/${d.id}/votes`, {
                            approve: true,
                          })
                        }
                      >
                        <Check size={13} />
                        {tr("Setuju", "Approve")}
                      </button>
                      <button
                        className="button secondary small-button"
                        disabled={disabled}
                        onClick={() =>
                          void action(`decisions/${d.id}/votes`, {
                            approve: false,
                          })
                        }
                      >
                        {tr("Tolak", "Reject")}
                      </button>
                    </>
                  )}
                  {d.status === "approved" &&
                    (["APPOINT", "GOVERNANCE_PROPOSAL"].includes(d.kind) ||
                      (detail.can_pay && d.proposer_id !== view.actor_id)) && (
                      <button
                        className="button primary small-button"
                        disabled={disabled}
                        onClick={() => void action(`decisions/${d.id}/execute`)}
                      >
                        {tr("Laksanakan mandat", "Execute mandate")}
                        <ArrowRight size={13} />
                      </button>
                    )}
                  {["voting", "approved"].includes(d.status) &&
                    (detail.can_manage || detail.can_pay) && (
                      <button
                        className="text-button"
                        disabled={disabled}
                        onClick={() => void action(`decisions/${d.id}/cancel`)}
                      >
                        {tr("Batalkan", "Cancel")}
                      </button>
                    )}
                </div>
              </article>
            ))}
            {!detail.decisions.length && (
              <p className="g-note">
                {tr("Belum ada keputusan anggota.", "No member decisions yet.")}
              </p>
            )}
            {o.status === "active" && (
              <details className="g-details">
                <summary>
                  {tr("Ajukan keputusan baru", "Propose a decision")}
                  <Plus size={15} />
                </summary>
                <form
                  onSubmit={(e) =>
                    submit(e, (d) => {
                      const parameters: Record<string, string | number> = {};
                      if (kind === "APPOINT") {
                        parameters.member_id = String(d.get("member"));
                        parameters.role = String(d.get("role"));
                      }
                      if (kind === "SPEND") {
                        parameters.payee_id = String(d.get("payee"));
                        parameters.amount_minor = Number(d.get("amount"));
                      }
                      if (kind === "MARKET_ORDER") {
                        parameters.region_id = o.home_region_id;
                        parameters.side = String(d.get("side"));
                        parameters.commodity = String(d.get("commodity"));
                        parameters.price_minor = Number(d.get("price"));
                        parameters.quantity = Number(d.get("quantity"));
                      }
                      if (kind === "SHIPMENT") {
                        const route = detail.routes.find(
                          (x) => x.id === d.get("route"),
                        );
                        parameters.route_id = String(d.get("route"));
                        parameters.route_version = route?.version || 0;
                        parameters.commodity = String(d.get("commodity"));
                        parameters.quantity = Number(d.get("quantity"));
                      }
                      if (kind === "GOVERNANCE_PROPOSAL") {
                        parameters.template_code = String(d.get("template"));
                        if (parameters.template_code === "ROAD_UPGRADE")
                          parameters.route_id = String(d.get("route"));
                      }
                      void action(`organizations/${o.id}/decisions`, {
                        kind,
                        parameters,
                      });
                    })
                  }
                >
                  <label>
                    {tr("Jenis keputusan", "Decision type")}
                    <select
                      value={kind}
                      onChange={(e) => setKind(e.target.value)}
                    >
                      {[
                        "APPOINT",
                        "SPEND",
                        ...(o.organization_type === "cooperative"
                          ? ["MARKET_ORDER", "SHIPMENT"]
                          : []),
                        "GOVERNANCE_PROPOSAL",
                      ].map((k) => (
                        <option key={k} value={k}>
                          {label(k)}
                        </option>
                      ))}
                    </select>
                  </label>
                  {kind === "APPOINT" && (
                    <div className="g-form-pair">
                      <label>
                        {tr("Anggota yang dipilih", "Nominated member")}
                        <select name="member">
                          {members.map((m) => (
                            <option
                              key={m.member_actor_id}
                              value={m.member_actor_id}
                            >
                              {m.name}
                            </option>
                          ))}
                        </select>
                      </label>
                      <label>
                        {tr("Peran", "Role")}
                        <select name="role">
                          {["treasurer", "chairperson", "moderator"].map(
                            (k) => (
                              <option key={k} value={k}>
                                {label(k)}
                              </option>
                            ),
                          )}
                        </select>
                      </label>
                    </div>
                  )}
                  {kind === "SPEND" && (
                    <div className="g-form-pair">
                      <label>
                        {tr("Penerima pembayaran", "Payee")}
                        <select name="payee" required>
                          {payees.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                        </select>
                      </label>
                      <label>
                        {tr("Jumlah (NUS)", "Amount (NUS)")}
                        <input
                          name="amount"
                          type="number"
                          min={1}
                          max={1000000}
                          defaultValue={100}
                          required
                        />
                      </label>
                    </div>
                  )}
                  {kind === "MARKET_ORDER" && (
                    <div className="g-form-pair">
                      <label>
                        {tr("Sisi order", "Order side")}
                        <select name="side">
                          <option value="buy">{tr("Beli", "Buy")}</option>
                          <option value="sell">{tr("Jual", "Sell")}</option>
                        </select>
                      </label>
                      <label>
                        {tr("Harga per unit (NUS)", "Unit price (NUS)")}
                        <input
                          name="price"
                          type="number"
                          required
                          min={1}
                          max={1000000}
                          defaultValue={25}
                        />
                      </label>
                    </div>
                  )}
                  {["MARKET_ORDER", "SHIPMENT"].includes(kind) && (
                    <div className="g-form-pair">
                      <label>
                        {tr("Komoditas", "Commodity")}
                        <select name="commodity">
                          {[
                            "GRAIN",
                            "VEGETABLE",
                            "LUMBER",
                            "FOOD",
                            "TOOLS",
                          ].map((k) => (
                            <option key={k} value={k}>
                              {label(k)}
                            </option>
                          ))}
                        </select>
                      </label>
                      <label>
                        {tr("Jumlah unit", "Quantity")}
                        <input
                          name="quantity"
                          type="number"
                          min={1}
                          max={1000}
                          required
                          defaultValue={1}
                        />
                      </label>
                    </div>
                  )}
                  {["SHIPMENT", "GOVERNANCE_PROPOSAL"].includes(kind) && (
                    <label>
                      {tr("Rute tujuan", "Destination route")}
                      <select name="route" required>
                        {detail.routes.map((r) => (
                          <option key={r.id} value={r.id}>
                            {
                              view.regions.find(
                                (x) => x.id === r.destination_id,
                              )?.name
                            }{" "}
                            · {Math.round(r.duration_seconds / 60)}{" "}
                            {tr("menit", "minutes")}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {kind === "GOVERNANCE_PROPOSAL" && (
                    <label>
                      {tr(
                        "Usulan pembangunan publik",
                        "Public development proposal",
                      )}
                      <select name="template">
                        {["ROAD_UPGRADE", "IRRIGATION", "MARKET_FACILITY"].map(
                          (k) => (
                            <option key={k} value={k}>
                              {label(k)}
                            </option>
                          ),
                        )}
                      </select>
                      <small>
                        {tr(
                          "Usulan tetap diproses musyawarah pemerintah. Organisasi tidak memperoleh kewenangan pejabat.",
                          "The proposal still follows government deliberation. Organization membership grants no government authority.",
                        )}
                      </small>
                    </label>
                  )}
                  <button className="button primary" disabled={disabled}>
                    {tr("Ajukan ke anggota", "Submit to members")}
                    <ArrowRight size={15} />
                  </button>
                </form>
              </details>
            )}
          </div>
          <div className="g-two c-assets">
            <div>
              <h3 className="c-subheading">
                {tr(
                  "Gudang & aktivitas ekonomi",
                  "Inventory & economic activity",
                )}
              </h3>
              {!detail.warehouse.length && (
                <p className="g-note">
                  {tr("Gudang masih kosong.", "Inventory is empty.")}
                </p>
              )}
              {detail.warehouse.map((w, i) => (
                <div className="c-stock" key={i}>
                  <span>
                    {label(w.commodity)}
                    <small>
                      {view.regions.find((r) => r.id === w.region_id)?.name} ·{" "}
                      {label(w.bucket)}
                    </small>
                  </span>
                  <strong>{n(w.quantity)}</strong>
                </div>
              ))}
              {detail.orders.map((order) => (
                <div className="c-stock" key={order.id}>
                  <span>
                    {order.side === "buy"
                      ? tr("Beli", "Buy")
                      : tr("Jual", "Sell")}{" "}
                    {label(order.commodity)}
                    <small>
                      {order.remaining} · {n(order.price_minor)} NUS ·{" "}
                      {label(order.status)}
                    </small>
                  </span>
                  {detail.can_pay && order.status === "open" && (
                    <button
                      disabled={disabled}
                      className="text-button"
                      onClick={() =>
                        void action(
                          `organizations/${o.id}/orders/${order.id}/cancel`,
                        )
                      }
                    >
                      {tr("Batalkan order", "Cancel order")}
                    </button>
                  )}
                </div>
              ))}
              {detail.shipments.map((s) => (
                <div className="c-stock" key={s.id}>
                  <span>
                    {s.quantity} {label(s.commodity)}
                    <small>
                      {label(s.status)} · {date(s.arrives_at)}
                    </small>
                  </span>
                  <strong>{n(s.cost_minor)} NUS</strong>
                </div>
              ))}
            </div>
            <div>
              <h3 className="c-subheading">
                {tr("Jejak kas organisasi", "Organization treasury trail")}
              </h3>
              {!detail.ledger.length && (
                <p className="g-note">
                  {tr("Belum ada mutasi kas.", "No treasury entries yet.")}
                </p>
              )}
              {detail.ledger.slice(0, 12).map((l, i) => (
                <div className="c-stock" key={`${l.id}-${i}`}>
                  <span>
                    {{
                      ORGANIZATION_CAPITAL: tr(
                        "Modal anggota",
                        "Member capital",
                      ),
                      ORGANIZATION_MANDATE_RESERVE: tr(
                        "Pencadangan mandat",
                        "Mandate reserve",
                      ),
                      ORGANIZATION_MANDATE_RELEASE: tr(
                        "Pelepasan cadangan",
                        "Reserve release",
                      ),
                      ORGANIZATION_MANDATE_PAYMENT: tr(
                        "Pembayaran mandat",
                        "Mandate payment",
                      ),
                      MARKET_SETTLEMENT: tr(
                        "Perdagangan pasar",
                        "Market settlement",
                      ),
                      ORDER_ESCROW: tr("Cadangan order", "Order reserve"),
                      ORDER_REFUND: tr("Pengembalian order", "Order refund"),
                      LOGISTICS_FEE: tr("Biaya pengiriman", "Shipping cost"),
                    }[l.reason] ||
                      tr("Mutasi organisasi", "Organization entry")}
                    <small>
                      {date(l.created_at)} ·{" "}
                      {l.purpose === "cash" ? tr("Kas", "Cash") : "Escrow"}
                    </small>
                  </span>
                  <strong className={l.amount_minor < 0 ? "c-debit" : ""}>
                    {l.amount_minor > 0 ? "+" : ""}
                    {n(l.amount_minor)}
                  </strong>
                </div>
              ))}
            </div>
          </div>
        </section>
      )}
    </>
  );
}

function Activities({
  view,
  tr,
  label,
  n,
  date,
  action,
  disabled,
  serverNow,
}: Shared & { serverNow: () => number }) {
  const [template, setTemplate] = useState("COMMUNITY_MEETING"),
    [scope, setScope] = useState("mine");
  const p = view.profile[0],
    spec = view.templates.find((t) => t.code === template)!;
  const events = view.events.filter(
    (e) => scope === "all" || e.can_participate,
  );
  return (
    <>
      <section className="g-panel">
        <div className="g-section-title">
          <div>
            <div className="eyebrow">
              {tr(
                "WAKTU DAN SUMBER DAYA YANG KITA BAGIKAN",
                "THE TIME AND RESOURCES WE SHARE",
              )}
            </div>
            <h2>
              <CalendarDays size={19} />
              {tr(
                "Kegiatan yang menghubungkan",
                "Activities that bring us together",
              )}
            </h2>
          </div>
          <label className="c-filter">
            <select
              aria-label={tr("Cakupan kegiatan", "Activity scope")}
              value={scope}
              onChange={(e) => setScope(e.target.value)}
            >
              <option value="mine">
                {tr("Komunitasku", "My communities")}
              </option>
              <option value="all">
                {tr("Semua kegiatan publik", "All public activities")}
              </option>
            </select>
          </label>
        </div>
        <p className="g-note">
          {tr(
            "Pendaftaran bukan bukti kehadiran. Dana dan barang dipindahkan dari saldo serta stok nyata; tenaga diverifikasi setelah aktivitas berjadwal selesai. Reward menunggu target tercapai.",
            "Registration is not attendance. Funds and goods come from actual balances and inventory; labor is verified after scheduled work finishes. Rewards wait until the goal is met.",
          )}
        </p>
        <details className="g-details c-create">
          <summary>
            <span>
              <Plus size={14} /> {tr("Rencanakan kegiatan", "Plan an activity")}
            </span>
            <ArrowRight size={14} />
          </summary>
          <form
            onSubmit={(e) =>
              submit(e, (d) => {
                const destination = String(d.get("organizer"));
                void action("events", {
                  title: d.get("title"),
                  template_code: template,
                  starts_at: new Date(
                    serverNow() + Number(d.get("lead")) * 60000,
                  ).toISOString(),
                  capacity: Number(d.get("capacity")),
                  organization_id: destination.startsWith("org:")
                    ? destination.slice(4)
                    : "",
                  neighborhood_id: destination.startsWith("unit:")
                    ? destination.slice(5)
                    : "",
                });
              })
            }
          >
            <div className="g-form-pair">
              <label>
                {tr("Nama kegiatan", "Activity title")}
                <input
                  name="title"
                  minLength={3}
                  maxLength={120}
                  required
                  placeholder={tr(
                    "Pertemuan warga RT 001",
                    "RT 001 community meeting",
                  )}
                />
              </label>
              <label>
                {tr("Jenis kegiatan", "Activity template")}
                <select
                  value={template}
                  onChange={(e) => setTemplate(e.target.value)}
                >
                  {view.templates.map((t) => (
                    <option key={t.code} value={t.code}>
                      {label(t.code)}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label>
              {tr("Penyelenggara / komunitas", "Organizer / community")}
              <select name="organizer">
                <option value={`unit:${p.neighborhood_id}`}>
                  {p.rt_name} · {p.region_name}
                </option>
                <option value={`unit:${p.rw_id}`}>
                  {p.rw_name} · {p.region_name}
                </option>
                <option value="region">
                  {tr("Warga wilayah", "Regional community")} · {p.region_name}
                </option>
                {view.organizations
                  .filter(
                    (o) =>
                      o.status === "active" &&
                      o.my_status === "active" &&
                      ["chairperson", "moderator"].includes(o.my_role || ""),
                  )
                  .map((o) => (
                    <option key={o.id} value={`org:${o.id}`}>
                      {o.name}
                    </option>
                  ))}
              </select>
            </label>
            <div className="g-form-pair">
              <label>
                {tr("Mulai dalam", "Starts in")}
                <select name="lead">
                  <option value="1">1 {tr("menit", "minute")}</option>
                  <option value="5">5 {tr("menit", "minutes")}</option>
                  <option value="30">30 {tr("menit", "minutes")}</option>
                  <option value="60">60 {tr("menit", "minutes")}</option>
                </select>
              </label>
              <label>
                {tr("Kapasitas peserta", "Participant capacity")}
                <input
                  name="capacity"
                  type="number"
                  min={spec.minimum_participants}
                  max={50}
                  defaultValue={10}
                  required
                />
              </label>
            </div>
            <div className="g-cost">
              <strong>
                {label(template)} · {spec.duration_seconds / 60}{" "}
                {tr("menit nyata", "real minutes")}
              </strong>
              <span>
                {spec.currency_minor > 0
                  ? `${n(spec.currency_minor)} NUS · `
                  : ""}
                {Object.entries(spec.goods)
                  .map(([k, q]) => `${q} ${label(k)}`)
                  .join(" · ")}
                {Object.keys(spec.goods).length > 0 ? " · " : ""}
                {spec.labor} {tr("poin tenaga", "labor points")} ·{" "}
                {spec.minimum_participants}{" "}
                {tr("peserta aktif minimum", "active participants minimum")}
              </span>
            </div>
            <button className="button primary" disabled={disabled}>
              {tr("Jadwalkan kegiatan", "Schedule activity")}
              <ArrowRight size={14} />
            </button>
          </form>
        </details>
      </section>
      <div className="c-events-grid">
        {events.map((event) => (
          <ActivityCard
            key={event.id}
            {...{ view, tr, label, n, date, action, disabled, event }}
          />
        ))}
        {!events.length && (
          <section className="g-panel g-empty c-wide">
            <CalendarDays size={36} />
            <h3>
              {tr(
                "Kegiatan pertama bisa dimulai darimu.",
                "The first activity can start with you.",
              )}
            </h3>
            <p>
              {tr(
                "Ajak warga bertemu, belajar, atau bergotong royong dengan jadwal dan kebutuhan yang jelas.",
                "Invite neighbors to meet, learn or work together with a clear schedule and shared goals.",
              )}
            </p>
          </section>
        )}
      </div>
      {view.labor_jobs.length > 0 && (
        <div className="g-notice">
          <Clock3 size={17} />
          {tr(
            "Aktivitas relawanmu sedang berjalan sampai",
            "Your volunteer work is running until",
          )}{" "}
          {date(view.labor_jobs[0].finish_at)}
        </div>
      )}
      <section className="g-panel">
        <div className="g-section-title">
          <h2>
            <BookOpen size={18} />
            {tr("Kontribusi yang dapat ditelusuri", "Traceable contributions")}
          </h2>
        </div>
        {!view.contributions.length && (
          <p className="g-note">
            {tr(
              "Belum ada kontribusi. Riwayatmu akan muncul setelah berpartisipasi.",
              "No contributions yet. Your record will appear when you participate.",
            )}
          </p>
        )}
        {view.contributions.map((c) => (
          <div key={c.id} className="c-stock">
            <span>
              {view.events.find((e) => e.id === c.event_id)?.title ||
                tr("Kegiatan komunitas", "Community activity")}
              <small>
                {label(c.kind)} · {n(c.quantity)}{" "}
                {c.kind === "currency"
                  ? "NUS"
                  : c.commodity
                    ? label(c.commodity)
                    : tr("poin", "points")}
                {c.ledger_journal_id
                  ? ` · ${tr("Bukti transaksi", "Transaction receipt")} #${c.ledger_journal_id.slice(0, 8)}`
                  : ""}
                {c.inventory_movement_id
                  ? ` · ${tr("Bukti barang", "Inventory receipt")} #${c.inventory_movement_id}`
                  : ""}
              </small>
            </span>
            <span className="g-tag">{label(c.status)}</span>
          </div>
        ))}
        <div className="g-principle">
          <ShieldCheck size={25} />
          <div>
            <h3>
              {tr(
                "Perubahan lahir dari kontribusi nyata.",
                "Change follows real contributions.",
              )}
            </h3>
            <p>
              {tr(
                "Jika target kegiatan gagal, dana dan barang dikembalikan. Tidak ada reward dari pendaftaran, donasi berulang, atau laporan yang belum ditinjau. Usulan yang membutuhkan kas pemerintah tetap melalui musyawarah resmi.",
                "If an activity fails, funds and goods are returned. Registration, repeated donations and unreviewed reports do not grant rewards. Proposals needing public funds still follow formal deliberation.",
              )}
            </p>
            <Link href="/governance" className="text-button">
              {tr("Buka ruang musyawarah", "Open government deliberation")}
              <ArrowRight size={13} />
            </Link>
          </div>
        </div>
      </section>
    </>
  );
}

function ActivityCard({
  event: e,
  view,
  tr,
  label,
  n,
  date,
  action,
  disabled,
}: Pick<
  Shared,
  "view" | "tr" | "label" | "n" | "date" | "action" | "disabled"
> & { event: SocialEvent }) {
  const [commodity, setCommodity] = useState(
    e.requirements[0]?.commodity || "",
  );
  const open = e.status === "contribution",
    can = e.can_participate && e.registered && open;
  const need = e.requirements.filter((r) => r.quantity > r.contributed);
  return (
    <article className="g-panel c-event-card" id={`event-${e.id}`}>
      <div className="g-row">
        <span className="c-calendar-icon">
          <CalendarDays size={22} />
        </span>
        <span className="g-tag">{label(e.status)}</span>
      </div>
      <div className="eyebrow">
        {label(e.template)} ·{" "}
        {view.regions.find((r) => r.id === e.region_id)?.name}
      </div>
      <h3>{e.title}</h3>
      <p>
        <Clock3 size={13} />
        {date(e.starts_at)} — {date(e.closes_at)}
      </p>
      <small>
        {e.participant_count}/{e.capacity}{" "}
        {tr("peserta terdaftar", "registered participants")} ·{" "}
        {tr("minimum", "minimum")} {e.minimum_participants}
      </small>
      <div className="c-event-progress">
        {e.currency_required > 0 && (
          <Progress
            name={tr("Dana terkumpul", "Funds contributed")}
            value={e.currency_contributed}
            target={e.currency_required}
            suffix=" NUS"
            n={n}
          />
        )}
        <Progress
          name={tr("Tenaga terverifikasi", "Verified labor")}
          value={e.labor_verified}
          target={e.labor_required}
          n={n}
        />
        {e.requirements.map((r) => (
          <Progress
            key={r.commodity}
            name={label(r.commodity)}
            value={r.contributed}
            target={r.quantity}
            n={n}
          />
        ))}
      </div>
      {e.can_participate &&
        !e.registered &&
        ["registration", "contribution"].includes(e.status) && (
          <button
            disabled={disabled}
            className="button secondary full"
            onClick={() => void action(`events/${e.id}/register`)}
          >
            {tr("Daftar kegiatan", "Register for activity")}
            <ArrowRight size={14} />
          </button>
        )}
      {e.registered && e.status === "registration" && (
        <p className="c-registered">
          <Check size={14} />
          {tr(
            "Kamu terdaftar. Kontribusi dibuka saat kegiatan dimulai.",
            "You are registered. Contributions open when the activity starts.",
          )}
        </p>
      )}
      {can && (
        <details className="g-details" open>
          <summary>
            {tr("Berikan kontribusi", "Make a contribution")}
            <HeartHandshake size={15} />
          </summary>
          {e.currency_required > e.currency_contributed && (
            <form
              onSubmit={(ev) =>
                submit(
                  ev,
                  (d) =>
                    void action(`events/${e.id}/contribute`, {
                      contribution_type: "currency",
                      amount_minor: Number(d.get("amount")),
                    }),
                )
              }
            >
              <label>
                {tr("Kontribusi dana (NUS)", "Contribute funds (NUS)")}
                <div className="c-inline-form">
                  <input
                    type="number"
                    name="amount"
                    min={1}
                    max={e.currency_required - e.currency_contributed}
                    defaultValue={Math.min(
                      50,
                      e.currency_required - e.currency_contributed,
                    )}
                    required
                  />
                  <button
                    className="button secondary small-button"
                    disabled={disabled}
                  >
                    {tr("Kontribusi", "Contribute")}
                  </button>
                </div>
              </label>
            </form>
          )}
          {need.length > 0 && (
            <form
              onSubmit={(ev) =>
                submit(
                  ev,
                  (d) =>
                    void action(`events/${e.id}/contribute`, {
                      contribution_type: "commodity",
                      commodity: d.get("commodity"),
                      quantity: Number(d.get("quantity")),
                    }),
                )
              }
            >
              <div className="g-form-pair">
                <label>
                  {tr("Barang dari inventorimu", "Goods from your inventory")}
                  <select
                    name="commodity"
                    value={
                      need.some((r) => r.commodity === commodity)
                        ? commodity
                        : need[0].commodity
                    }
                    onChange={(ev) => setCommodity(ev.target.value)}
                  >
                    {need.map((r) => (
                      <option key={r.commodity} value={r.commodity}>
                        {label(r.commodity)} ·{" "}
                        {view.inventory.find(
                          (i) =>
                            i.commodity === r.commodity &&
                            i.region_id === e.region_id,
                        )?.quantity || 0}{" "}
                        {tr("tersedia", "available")}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  {tr("Jumlah unit", "Quantity")}
                  <input
                    type="number"
                    name="quantity"
                    required
                    min={1}
                    max={
                      need.find((r) => r.commodity === commodity)?.quantity ||
                      1000
                    }
                    defaultValue={1}
                  />
                </label>
              </div>
              <button
                className="button secondary small-button"
                disabled={disabled}
              >
                {tr("Serahkan barang", "Contribute goods")}
              </button>
            </form>
          )}
          {e.labor_verified < e.labor_required && !e.labor_taken && (
            <button
              className="button primary full"
              disabled={disabled || view.labor_jobs.length > 0}
              onClick={() =>
                void action(`events/${e.id}/contribute`, {
                  contribution_type: "labor",
                })
              }
            >
              <HeartHandshake size={15} />
              {tr("Jadi relawan · 2 menit", "Volunteer · 2 minutes")}
            </button>
          )}
          {e.labor_taken && (
            <p className="c-registered">
              <Check size={14} />
              {tr(
                "Kontribusi tenagamu sudah tercatat.",
                "Your labor contribution is recorded.",
              )}
            </p>
          )}
        </details>
      )}
      {e.creator_id === view.actor_id && e.status === "registration" && (
        <button
          className="text-button c-leave"
          disabled={disabled}
          onClick={() => void action(`events/${e.id}/cancel`)}
        >
          {tr("Batalkan sebelum dimulai", "Cancel before start")}
        </button>
      )}
      {!e.can_participate && (
        <p className="g-note">
          {tr(
            "Keikutsertaan mengikuti domisili lingkungan atau keanggotaan organisasi.",
            "Participation follows neighborhood residency or organization membership.",
          )}
        </p>
      )}
    </article>
  );
}
function Progress({
  name,
  value,
  target,
  suffix = "",
  n,
}: {
  name: string;
  value: number;
  target: number;
  suffix?: string;
  n: (v: number) => string;
}) {
  return (
    <div className="c-progress-row">
      <div className="g-row">
        <span>{name}</span>
        <strong>
          {n(value)}/{n(target)}
          {suffix}
        </strong>
      </div>
      <div className="g-meter">
        <i
          style={{
            width: `${Math.min(100, target ? (value / target) * 100 : 100)}%`,
          }}
        />
      </div>
    </div>
  );
}

function Connections({
  view,
  en,
  tr,
  label,
  n,
  date,
  action,
  disabled,
  connectionPending,
  openChat,
}: Shared & { openChat: (sid: string) => void }) {
  const p = view.profile[0],
    [region, setRegion] = useState(p.region_id);
  const blocks = view.relationships.filter(
    (r) => r.kind === "block" && r.source_id === view.actor_id,
  );
  const moveWait =
    Date.parse(view.server_now) - Date.parse(p.started_at) <
    view.rules.residency_cooldown_seconds * 1000;
  return (
    <>
      <div className="g-two">
        <section className="g-panel">
          <div className="g-section-title">
            <h2>
              <HeartHandshake size={19} />
              {tr("Kenali warga lain", "Meet other citizens")}
            </h2>
            <span className="g-tag">
              {view.people.length} {tr("warga", "citizens")}
            </span>
          </div>
          {view.friend_requests
            .filter((r) => r.target_id === view.actor_id)
            .map((r) => (
              <div className="c-person-row" key={r.id}>
                <span className="c-letter-avatar">
                  {r.source_name.slice(0, 1)}
                </span>
                <div>
                  <strong>{r.source_name}</strong>
                  <small>
                    {tr("Mengajukan pertemanan", "Sent a friend request")}
                  </small>
                </div>
                <button
                  className="button secondary small-button"
                  disabled={disabled}
                  onClick={() => void action(`friend-requests/${r.id}/accept`)}
                  aria-busy={connectionPending?.path === `friend-requests/${r.id}/accept`}
                >
                  {connectionPending?.path === `friend-requests/${r.id}/accept`
                    ? tr("Menerima…", "Accepting…") : tr("Terima", "Accept")}
                </button>
              </div>
            ))}
          {view.people.map((person) => {
            const friend = view.relationships.some(
                (r) =>
                  r.kind === "friend" &&
                  [r.source_id, r.target_id].includes(person.id),
              ),
              professional = view.relationships.some(
                (r) =>
                  r.kind === "professional" &&
                  [r.source_id, r.target_id].includes(person.id),
              ),
              following = view.relationships.some(
                (r) =>
                  r.kind === "follow" &&
                  r.source_id === view.actor_id &&
                  r.target_id === person.id,
              ),
              pending = view.friend_requests.some((r) =>
                [r.source_id, r.target_id].includes(person.id),
              );
            return (
              <article className="c-person-card" key={person.id}>
                <div className="c-person-row">
                  <span className="c-letter-avatar">
                    {person.name.slice(0, 1)}
                  </span>
                  <div>
                    <strong>{person.name}</strong>
                    <small>
                      {person.region_name}
                      {friend
                        ? ` · ${tr("Teman", "Friend")}`
                        : professional
                          ? ` · ${tr("Rekan profesional", "Professional connection")}`
                          : ""}
                    </small>
                  </div>
                </div>
                {person.bio && <p>{person.bio}</p>}
                <div className="g-actions">
                  <button
                    className="button secondary small-button"
                    disabled={disabled}
                    aria-busy={connectionPending?.path === "follows" && connectionPending.target_id === person.id}
                    onClick={() =>
                      void action("follows", {
                        target_id: person.id,
                        active: !following,
                      })
                    }
                  >
                    {connectionPending?.path === "follows" && connectionPending.target_id === person.id
                      ? <><LoaderCircle size={14} className="spin" aria-hidden="true" />{tr("Menyimpan…", "Saving…")}</>
                      : following
                      ? tr("Berhenti mengikuti", "Unfollow")
                      : tr("Ikuti", "Follow")}
                  </button>
                  {!friend && !pending && (
                    <button
                      className="button secondary small-button"
                      disabled={disabled}
                      aria-busy={connectionPending?.path === "friend-requests" && connectionPending.target_id === person.id}
                      onClick={() =>
                        void action("friend-requests", { target_id: person.id })
                      }
                    >
                      {connectionPending?.path === "friend-requests" && connectionPending.target_id === person.id
                        ? <><LoaderCircle size={14} className="spin" aria-hidden="true" />{tr("Mengirim…", "Sending…")}</>
                        : tr("Tambah teman", "Add friend")}
                    </button>
                  )}
                  {pending && (
                    <span className="g-tag">
                      {tr("Permintaan tertunda", "Request pending")}
                    </span>
                  )}
                  {(friend || professional) && (
                    <button
                      className="button primary small-button"
                      disabled={disabled}
                      onClick={() =>
                        void action("conversations", {
                          target_id: person.id,
                        }).then((v) => {
                          if (v && typeof v.space_id === "string")
                            openChat(v.space_id);
                        })
                      }
                    >
                      <Mail size={13} />
                      {tr("Pesan", "Message")}
                    </button>
                  )}
                  <button
                    className="text-button c-leave"
                    disabled={disabled}
                    onClick={() =>
                      void action("blocks", {
                        target_id: person.id,
                        active: true,
                      })
                    }
                  >
                    {tr("Blokir", "Block")}
                  </button>
                </div>
              </article>
            );
          })}
          {!view.people.length && (
            <div className="g-empty">
              <Users size={35} />
              <h3>
                {tr(
                  "Tetangga baru, cerita baru.",
                  "New neighbors, new stories.",
                )}
              </h3>
              <p>
                {tr(
                  "Profil pemain lain akan tampil saat mereka bergabung di dunia ini. NPC tetap disimulasikan sebagai kelompok penduduk.",
                  "Other player profiles appear when they join this world. NPCs remain simulated population cohorts.",
                )}
              </p>
            </div>
          )}
          <details className="g-details">
            <summary>
              {tr("Karakter yang kamu blokir", "Characters you blocked")} (
              {blocks.length})
            </summary>
            {blocks.map((b) => (
              <div key={b.target_id} className="c-stock">
                <span>{b.target_name}</span>
                <button
                  className="text-button"
                  disabled={disabled}
                  onClick={() =>
                    void action("blocks", {
                      target_id: b.target_id,
                      active: false,
                    })
                  }
                >
                  {tr("Buka blokir", "Unblock")}
                </button>
              </div>
            ))}
          </details>
        </section>
        <section className="g-panel">
          <div className="g-section-title">
            <h2>
              <Sprout size={19} />
              {tr("Identitas & domisilimu", "Your identity & residency")}
            </h2>
          </div>
          <h3 className="c-subheading">{p.name}</h3>
          <p className="g-note">
            {p.rt_name} · {p.rw_name} · {p.region_name}
          </p>
          <form
            onSubmit={(e) =>
              submit(
                e,
                (d) =>
                  void action("profile", {
                    bio: d.get("bio"),
                    allow_dm: d.get("allow_dm") === "on",
                  }),
              )
            }
          >
            <label>
              {tr("Tentang karakter", "About your character")}
              <textarea
                name="bio"
                maxLength={500}
                defaultValue={p.bio}
                placeholder={tr(
                  "Ceritakan peranmu di Nusa. Gunakan identitas fiktif.",
                  "Share your role in Nusa. Use a fictional identity.",
                )}
              />
            </label>
            <label className="c-check">
              <input
                name="allow_dm"
                type="checkbox"
                defaultChecked={p.allow_dm}
              />
              <span>
                {tr(
                  "Izinkan pesan dari teman atau rekan profesional",
                  "Allow messages from friends or professional connections",
                )}
              </span>
            </label>
            <button className="button secondary" disabled={disabled}>
              {tr("Simpan profil", "Save profile")}
            </button>
          </form>
          <details className="g-details">
            <summary>
              {tr(
                "Pindah domisili / lingkungan",
                "Change residency / neighborhood",
              )}
              <Globe2 size={15} />
            </summary>
            <p className="g-note">
              {tr(
                "Satu karakter memiliki satu domisili aktif. Jeda pindah 24 jam; pejabat aktif harus menyelesaikan masa tugas. Riwayat memilih dan kontribusi tetap tersimpan.",
                "A character has one active residency. Moves have a 24-hour cooldown; serving officials must finish their term. Voting and contribution histories remain intact.",
              )}
            </p>
            {p.holds_office || moveWait ? (
              <p className="c-registered">
                <ShieldCheck size={15} />
                {p.holds_office
                  ? tr(
                      "Perpindahan dibatasi karena kamu masih memegang jabatan.",
                      "You currently hold an office, so moving is restricted.",
                    )
                  : tr(
                      "Jeda 24 jam sejak penetapan domisili belum berakhir.",
                      "The 24-hour residency cooldown has not ended.",
                    )}
              </p>
            ) : (
              <form
                onSubmit={(e) =>
                  submit(
                    e,
                    (d) =>
                      void action("residency", {
                        region_id: region,
                        neighborhood_id: d.get("unit"),
                      }),
                  )
                }
              >
                <label>
                  {tr("Wilayah tujuan", "Destination region")}
                  <select
                    value={region}
                    onChange={(e) => setRegion(e.target.value)}
                  >
                    {view.regions.map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  {tr("Lingkungan RT", "RT neighborhood")}
                  <select name="unit" key={region}>
                    {view.neighborhoods
                      .filter(
                        (u) => u.region_id === region && u.unit_type === "rt",
                      )
                      .map((u) => (
                        <option key={u.id} value={u.id}>
                          {u.name}
                        </option>
                      ))}
                  </select>
                </label>
                <button className="button secondary" disabled={disabled}>
                  {tr("Tetapkan domisili baru", "Set new residency")}
                </button>
              </form>
            )}
          </details>
        </section>
      </div>
      <section className="g-panel">
        <div className="g-section-title">
          <h2>
            <ShieldCheck size={19} />
            {tr(
              "Reputasi dari bukti, bukan popularitas",
              "Reputation from evidence, not popularity",
            )}
          </h2>
          <span className="g-tag">
            {tr("Batas harian", "Daily cap")} +{view.rules.daily_reputation_cap}
          </span>
        </div>
        <div className="c-reputation-cards">
          {view.reputation.map((r) => (
            <div key={r.dimension}>
              <small>{label(r.dimension)}</small>
              <strong>
                {r.score}
                <span>/100</span>
              </strong>
              <div className="g-meter">
                <i style={{ width: `${r.score}%` }} />
              </div>
            </div>
          ))}
        </div>
        {view.reputation_sources.map((r, i) => (
          <div className="c-stock" key={i}>
            <span>
              {label(r.dimension)}
              <small>
                {{
                  employment: tr(
                    "Kontrak pekerjaan selesai",
                    "Completed employment contract",
                  ),
                  community_event: tr(
                    "Kegiatan komunitas terverifikasi",
                    "Verified community activity",
                  ),
                  public_work: tr(
                    "Padat karya selesai",
                    "Completed public work",
                  ),
                  public_project: tr(
                    "Proyek publik terverifikasi",
                    "Verified public project",
                  ),
                }[r.source_type] ||
                  tr("Sumber terverifikasi", "Verified source")}{" "}
                · {date(r.created_at)}
              </small>
            </span>
            <strong>
              {r.applied_delta > 0 ? "+" : ""}
              {n(r.applied_delta)}
              {r.applied_delta < r.delta && (
                <small>{tr("Batas reward", "Reward capped")}</small>
              )}
            </strong>
          </div>
        ))}
        {!view.reputation_sources.length && (
          <p className="g-note">
            {tr(
              "Nilai awal netral 50. Selesaikan pekerjaan atau kontribusi terverifikasi untuk membangun rekam jejakmu.",
              "Scores start at a neutral 50. Complete verified work or contributions to build your record.",
            )}
          </p>
        )}
      </section>
      <div className="g-two">
        <section className="g-panel" id="notifications">
          <div className="g-section-title">
            <h2>
              <Bell size={18} />
              {tr("Notifikasi pribadi", "Your notifications")}
            </h2>
          </div>
          {view.notifications.map((note) => (
            <div className="c-news" key={note.id}>
              <span className="g-audit-dot" />
              <div>
                <strong>
                  {newsLabels[note.event_key]?.[en ? 1 : 0] ||
                    tr(
                      "Aktivitas komunitas tercatat",
                      "A community activity was recorded",
                    )}
                </strong>
                <small>{date(note.created_at)}</small>
              </div>
            </div>
          ))}
          {!view.notifications.length && (
            <p className="g-note">
              {tr("Belum ada notifikasi.", "No notifications yet.")}
            </p>
          )}
        </section>
        <section className="g-panel">
          <div className="g-section-title">
            <h2>
              <ShieldCheck size={18} />
              {tr("Laporan & peninjauan", "Reports & review")}
            </h2>
          </div>
          {view.reports.map((r) => (
            <div key={r.id} className="c-report">
              <div className="g-row">
                <strong>{r.reason}</strong>
                <span className="g-tag">{label(r.status)}</span>
              </div>
              <small>{date(r.created_at)}</small>
              {r.can_review && r.status === "open" && (
                <details className="g-details">
                  <summary>{tr("Tinjau laporan", "Review report")}</summary>
                  <form
                    onSubmit={(e) =>
                      submit(
                        e,
                        (d) =>
                          void action(`reports/${r.id}/review`, {
                            action: d.get("action"),
                            reason: d.get("reason"),
                          }),
                      )
                    }
                  >
                    <label>
                      {tr("Keputusan moderasi", "Moderation decision")}
                      <select name="action">
                        <option value="hide">
                          {tr("Sembunyikan pesan", "Hide message")}
                        </option>
                        <option value="mute">
                          {tr("Mute pengirim 1 jam", "Mute sender for 1 hour")}
                        </option>
                        <option value="reject">
                          {tr("Tolak laporan", "Reject report")}
                        </option>
                      </select>
                    </label>
                    <label>
                      {tr("Alasan peninjauan", "Review reason")}
                      <textarea name="reason" maxLength={500} required />
                    </label>
                    <button
                      className="button secondary small-button"
                      disabled={disabled}
                    >
                      {tr("Catat keputusan", "Record decision")}
                    </button>
                  </form>
                </details>
              )}
            </div>
          ))}
          {!view.reports.length && (
            <p className="g-note">
              {tr(
                "Laporan ditangani sesuai cakupan moderator. Pengurus organisasi tidak dapat membuka pesan langsung milik orang lain.",
                "Reports follow moderator scope. Organization officers cannot open other people’s direct messages.",
              )}
            </p>
          )}
        </section>
      </div>
    </>
  );
}
