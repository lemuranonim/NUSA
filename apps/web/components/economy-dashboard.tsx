"use client";
import { useActionFeedback } from "../lib/use-action-feedback";
import { gameFetch } from "../lib/api-client";
import Link from "./localized-link";
import { usePageAnchor } from "../lib/use-page-anchor";
import { useSearchParams } from "next/navigation";
import { useNusa, notifyWorldChange } from "./nusa-provider";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  Building2,
  Check,
  ChevronRight,
  Clock3,
  Factory,
  Globe2,
  Landmark,
  LoaderCircle,
  Package,
  ShieldCheck,
  Store,
  Truck,
  Users,
  Wallet,
  Wheat,
} from "lucide-react";
import type { EconView } from "../lib/economy-types";
import { EconomyMarketplace } from "./economy-marketplace";
import flow from "./economy-flow.module.css";

const names: Record<string, [string, string]> = {
  GRAIN: ["Gabah", "Grain"],
  VEGETABLE: ["Sayuran", "Vegetables"],
  LUMBER: ["Kayu", "Lumber"],
  FOOD: ["Pangan olahan", "Food"],
  TOOLS: ["Peralatan", "Tools"],
};
const reasons: Record<string, [string, string]> = {
  STARTER_RESERVE_TRANSFER: [
    "Modal awal dari cadangan",
    "Starter reserve transfer",
  ],
  BUSINESS_CAPITAL: ["Modal usaha", "Business capital"],
  BUSINESS_REGISTRATION: ["Pendaftaran usaha", "Business registration"],
  OWNER_CAPITAL_TRANSFER: ["Perpindahan modal", "Owner capital transfer"],
  PLAYER_TRANSFER: ["Transfer antarwarga", "Player transfer"],
  MARKET_SETTLEMENT: ["Perdagangan pasar", "Market settlement"],
  ORDER_ESCROW: ["Reservasi dana order", "Order fund reservation"],
  ORDER_REFUND: ["Pengembalian dana order", "Order fund refund"],
  PRODUCTION_WAGE_ESCROW: [
    "Reservasi upah produksi",
    "Production wage reservation",
  ],
  PRODUCTION_WAGE: ["Upah produksi", "Production wage"],
  PRODUCTION_WAGE_REFUND: [
    "Pengembalian upah produksi",
    "Production wage refund",
  ],
  EMPLOYMENT_ESCROW: ["Reservasi upah kerja", "Employment wage reservation"],
  EMPLOYMENT_WAGE: ["Upah kontrak kerja", "Contract work wage"],
  LOGISTICS_FEE: ["Pembayaran logistik", "Logistics fee"],
  PUBLIC_PROJECT_COMMITMENT: [
    "Komitmen proyek publik",
    "Public project commitment",
  ],
  PUBLIC_PROJECT_WAGE: ["Upah proyek publik", "Public project wage"],
  PUBLIC_PROJECT_UNUSED_FUNDS: [
    "Pengembalian sisa anggaran",
    "Unused project fund refund",
  ],
};

export function EconomyDashboard() {
  const nusa = useNusa();
  const { locale, region, setRegion } = nusa;
  const identity = nusa.economy?.player_id || "";
  const query = useSearchParams();
  const en = locale === "en";
  const tr = (id: string, english: string) => (en ? english : id);
  const [view, setView] = useState<EconView | null>(null),
    [commodity, setCommodity] = useState("GRAIN"),
    [actor, setActor] = useState("");
  const [busy, setBusy] = useState(false),
    [offline, setOffline] = useState(false),
    [notice, setNotice] = useState(""),
    [error, setError] = useState(false),
    [now, setNow] = useState(0),
    [offset, setOffset] = useState(0);
  const feedbackRef = useActionFeedback(notice);
  const [side, setSide] = useState<"buy" | "sell">("buy");
  const [loadedMarket, setLoadedMarket] = useState<{
    region: string;
    commodity: string;
  } | null>(null);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({
    business: false,
    logistics: false,
    ledger: false,
  });
  const [businessName, setBusinessName] = useState(""),
    [recipe, setRecipe] = useState("GRAIN"),
    [batches, setBatches] = useState(1),
    [destination, setDestination] = useState(""),
    [shipQuantity, setShipQuantity] = useState(1),
    [capital, setCapital] = useState(100);
  const reading = useRef(0);
  const mutating = useRef(false);
  const n = (x: number) => x.toLocaleString(en ? "en-US" : "id-ID");
  const item = (code: string) => names[code]?.[en ? 1 : 0] || code;
  const brand = (
    <>
      <span className="brand-mark">
        N<span>•</span>
      </span>
      <span>
        NUSA
        <small>
          {tr("Satu dunia, banyak cerita.", "One world, countless stories.")}
        </small>
      </span>
    </>
  );
  useEffect(() => {
    const c = query.get("commodity");
    if (c && ["GRAIN", "VEGETABLE", "LUMBER", "FOOD", "TOOLS"].includes(c))
      setCommodity(c);
    const intent = query.get("intent");
    if (intent === "buy" || intent === "sell") setSide(intent);
  }, [query]);
  const load = useCallback(async () => {
    const request = ++reading.current;
    try {
      const response = await gameFetch(
        `/v1/economy?${new URLSearchParams({ region_id: region, commodity })}`,
        { cache: "no-store" },
      );
      if (!response.ok) throw Error();
      const data: EconView = await response.json();
      if (request !== reading.current) return;
      setView(data);
      setLoadedMarket({
        region:
          region ||
          data.regions.find((r) => r.code === "SUMBERJATI")?.id ||
          data.regions[0]?.id ||
          "",
        commodity,
      });
      setOffline(false);
      setOffset(Date.parse(data.server_time) - Date.now());
      setNow(Date.now());
      if (!region)
        setRegion(
          data.regions.find((r) => r.code === "SUMBERJATI")?.id ||
            data.regions[0]?.id ||
            "",
        );
    } catch {
      if (request === reading.current) setOffline(true);
    }
  }, [region, commodity, identity]);
  useEffect(() => {
    reading.current++;
    setView(null);
    setLoadedMarket(null);
    setActor(identity);
  }, [identity]);
  useEffect(() => {
    const refresh = () => void load();
    window.addEventListener("nusa:refresh", refresh);
    return () => window.removeEventListener("nusa:refresh", refresh);
  }, [load]);

  useEffect(() => {
    void load();
    const interval = setInterval(() => void load(), 10000);
    return () => clearInterval(interval);
  }, [load]);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  useEffect(() => {
    if (view?.actors?.length && !view.actors.some((a) => a.id === actor))
      setActor(view.player_id || view.actors[0].id);
  }, [view, actor]);
  useEffect(() => {
    const expand = (section: string) => {
      if (["business", "logistics", "ledger"].includes(section))
        setExpanded((previous) =>
          previous[section] ? previous : { ...previous, [section]: true },
        );
    };
    const openSection = () => expand(window.location.hash.slice(1));
    // Next Link changes hash with pushState. Capture that navigation too,
    // including a link to a panel the player closed at the current hash.
    const followSection = (event: MouseEvent) => {
      if (
        event.button ||
        event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link =
        event.target instanceof Element
          ? event.target.closest("a[href]")
          : null;
      if (!(link instanceof HTMLAnchorElement)) return;
      const target = new URL(link.href);
      if (
        target.origin === window.location.origin &&
        target.pathname === window.location.pathname
      )
        expand(target.hash.slice(1));
    };
    openSection();
    window.addEventListener("hashchange", openSection);
    document.addEventListener("click", followSection, true);
    return () => {
      window.removeEventListener("hashchange", openSection);
      document.removeEventListener("click", followSection, true);
    };
  }, []);
  usePageAnchor(view);
  const errors: Record<string, [string, string]> = {
    insufficient_energy: [
      "Energi belum cukup; tunggu pemulihan.",
      "Insufficient energy; wait for recovery.",
    ],
    unconfirmed_action: [
      "Periksa tindakan sebelumnya melalui pemberitahuan di atas.",
      "Check the previous action using the notice above.",
    ],
    insufficient_funds: [
      "Saldo tersedia tidak mencukupi.",
      "Insufficient available balance.",
    ],
    insufficient_available_stock: [
      "Stok tersedia tidak mencukupi. Barang yang dipesan atau dikirim sedang terkunci.",
      "Insufficient available stock. Reserved and transit goods are locked.",
    ],
    insufficient_capacity_or_labor: [
      "Kapasitas, tenaga kerja, sumber daya, atau batas aktivitas belum tersedia.",
      "Capacity, labor, resources or activity allowance is unavailable.",
    ],
    idempotency_or_state_conflict: [
      "Status sudah berubah. Perbarui data sebelum mencoba kembali.",
      "The state has changed. Refresh before trying again.",
    ],
    forbidden: [
      "Aksi ini tidak dapat dilakukan oleh akun ini.",
      "This account cannot perform that action.",
    ],
    authentication_required: [
      "Sesi berakhir. Masuk kembali ke akunmu.",
      "Your session expired. Sign in to your account again.",
    ],
    invalid_request: [
      "Periksa kembali pilihan dan jumlahnya.",
      "Check your selections and quantities.",
    ],
  };
  async function action(
    path: string,
    payload: unknown,
    success: string | ((receipt: unknown) => string),
  ) {
    if (mutating.current) return;
    mutating.current = true;
    setBusy(true);
    setNotice("");
    try {
      const receipt = await nusa.mutate(`/v1/economy/${path}`, payload, {
        refresh: "none",
      });
      setError(false);
      setNotice(typeof success === "function" ? success(receipt) : success);
      notifyWorldChange();
      return receipt;
    } catch (e) {
      setError(true);
      const code = e instanceof Error ? e.message : "";
      setNotice(
        errors[code]?.[en ? 1 : 0] ||
          tr(
            "Aksi belum terkonfirmasi. Coba kembali dengan pilihan yang sama untuk memeriksa hasilnya.",
            "Action unconfirmed. Retry the same action to check its result.",
          ),
      );
    } finally {
      void load();
      mutating.current = false;
      setBusy(false);
    }
  }
  function submit(event: FormEvent, fn: () => void) {
    event.preventDefault();
    fn();
  }
  const remaining = (at: string) => {
    const s = Math.max(0, Math.ceil((Date.parse(at) - now - offset) / 1000));
    return s === 0
      ? tr("Menunggu worker", "Awaiting worker")
      : `${Math.floor(s / 60)}m ${String(s % 60).padStart(2, "0")}s`;
  };
  if (!view)
    return (
      <main className="connection">
        <Link className="brand" href="/">
          {brand}
        </Link>
        <h1>{tr("Menghubungkan ekonomi Nusa", "Connecting Nusa’s economy")}</h1>
        {offline ? (
          <>
            <p>
              {tr(
                "Pasar belum dapat dihubungi. Periksa koneksi lalu coba lagi.",
                "The market is unavailable. Check your connection and retry.",
              )}
            </p>
            <button className="button primary" onClick={() => void load()}>
              {tr("Coba lagi", "Retry")}
            </button>
          </>
        ) : (
          <LoaderCircle className="spin" />
        )}
      </main>
    );
  const current = view.regions.find((r) => r.id === region),
    selectedActor = view.actors?.find((a) => a.id === actor),
    myBusinesses = view.businesses.filter((b) => b.owner_id === view.player_id),
    business = myBusinesses.find((b) => b.id === actor);
  const stock = (view.inventory || []).filter(
      (i) =>
        i.actor_id === actor &&
        i.region_id === region &&
        i.commodity === commodity,
    ),
    available = stock.find((i) => i.bucket === "available")?.quantity || 0;
  const route = view.routes.find(
    (r) => r.source_id === region && r.destination_id === destination,
  );
  const recipeDetails = view.rules.recipes.find(
    (r) => r.code === business?.recipe,
  );
  const routeCost = route
    ? route.base_cost_minor +
      Math.ceil(
        (route.distance *
          shipQuantity *
          route.rate_minor *
          (15000 - route.infrastructure * 100)) /
          10000,
      )
    : 0;
  const regionName = (id: string) =>
    view.regions.find((r) => r.id === id)?.name || "—";
  const status = (value: string) =>
    ({
      open: tr("Aktif", "Open"),
      filled: tr("Terpenuhi", "Filled"),
      cancelled: tr("Dibatalkan", "Cancelled"),
      running: tr("Dikerjakan", "Running"),
      completed: tr("Selesai", "Completed"),
      in_transit: tr("Dalam perjalanan", "In transit"),
      delivered: tr("Tiba", "Delivered"),
    })[value] || value;
  const activeJobs = (view.jobs || []).filter((j) => j.status === "running");
  return (
    <div className="app-shell foundation economy">
      <div className="main-shell">
        <main id="economy-content" className="page-content f-content">
          <div className="page-heading">
            <div>
              <span className="eyebrow">
                {tr("PASAR & PENGHIDUPAN", "MARKET & LIVELIHOOD")}
              </span>
              <h1>
                {tr(
                  "Dari barangmu, jadi peluang baru.",
                  "Your goods. New possibilities.",
                )}
              </h1>
              <p>
                {tr(
                  "Jual hasil panen, beli benih dan kebutuhan, atau lanjutkan perjalanan usahamu.",
                  "Sell your harvest, buy seeds and supplies, or grow your business.",
                )}
              </p>
            </div>
            <span className="f-world-stamp">
              <Globe2 size={18} />
              NUSA Alpha · {tr("Hari", "Day")} {view.summary.last_tick + 1}
            </span>
          </div>
          {offline && (
            <div className="offline-banner" role="status">
              {tr(
                "Menampilkan data terakhir. Aksi akan diperiksa kembali oleh server.",
                "Showing the last known state. Actions will be validated by the server.",
              )}
            </div>
          )}
          {notice && (
            <div
              ref={feedbackRef}
              tabIndex={-1}
              data-action-feedback
              aria-atomic="true"
              className={`e-notice ${flow.feedback} ${error ? "error" : ""}`}
              role={error ? "alert" : "status"}
            >
              {error ? <ShieldCheck size={17} /> : <Check size={17} />}
              <span>{notice}</span>
              <button
                onClick={() => setNotice("")}
                aria-label={tr("Tutup pesan", "Dismiss message")}
              >
                ×
              </button>
            </div>
          )}
          <section
            className={flow.goals}
            aria-label={tr("Pilih tujuan ekonomi", "Choose an economy task")}
          >
            <h2>
              {tr("Apa yang ingin kamu lakukan?", "What would you like to do?")}
            </h2>
            <div className={flow.goalGrid}>
              <a
                href="#market"
                className={flow.goal + " " + flow.sellGoal}
                onClick={() => {
                  setSide("sell");
                  setCommodity("GRAIN");
                  if (view.player_id) setActor(view.player_id);
                  if (nusa.life?.profile[0]?.region_id)
                    setRegion(nusa.life.profile[0].region_id);
                }}
              >
                <Wheat size={30} />
                <span>
                  <strong>{tr("Jual hasil panen", "Sell your harvest")}</strong>
                  <p>
                    {tr(
                      "Punya gabah atau hasil produksi? Pilih barangmu, lalu temukan pembeli atau pasang harga.",
                      "Have grain or finished goods? Choose your stock, then find a buyer or list your price.",
                    )}
                  </p>
                  <small>{tr("Barangmu → NUS", "Your goods → NUS")}</small>
                </span>
                <ArrowUpRight size={22} />
              </a>
              <a
                href="#market"
                className={flow.goal + " " + flow.buyGoal}
                onClick={() => {
                  setSide("buy");
                  setCommodity("GRAIN");
                  if (view.player_id) setActor(view.player_id);
                }}
              >
                <Store size={30} />
                <span>
                  <strong>
                    {tr("Beli benih & kebutuhan", "Buy seeds & supplies")}
                  </strong>
                  <p>
                    {tr(
                      "Cari gabah untuk benih, pangan, atau bahan usaha. Lihat harga dan batas belanjamu sebelum membeli.",
                      "Find grain for seed, food, or business inputs. See the price and your spending limit first.",
                    )}
                  </p>
                  <small>
                    {tr("NUS → barang untukmu", "NUS → goods for you")}
                  </small>
                </span>
                <ArrowDownLeft size={22} />
              </a>
            </div>
            <nav
              className={flow.secondaryLinks}
              aria-label={tr(
                "Kegiatan ekonomi lainnya",
                "More economy activities",
              )}
            >
              <a href="#business">
                <Factory size={16} />
                {tr("Usaha & pekerjaan", "Business & work")}
              </a>
              <a href="#logistics">
                <Truck size={16} />
                {tr("Kirim barang", "Ship goods")}
              </a>
              <a href="#ledger">
                <Wallet size={16} />
                {tr("Riwayat uang", "Money history")}
              </a>
            </nav>
          </section>
          {!view.authenticated && (
            <section className="e-onboarding">
              <div>
                <h2>
                  {tr("Ceritamu dimulai di sini.", "Your story starts here.")}
                </h2>
                <p>
                  {tr(
                    "Masuk sekali untuk bekerja, berdagang, dan berkontribusi dengan karakter yang sama.",
                    "Enter once to work, trade and contribute as the same character.",
                  )}
                </p>
              </div>
              <Link href="/#start" className="button primary">
                {tr("Mulai ceritamu", "Start your story")}
                <ArrowRight size={15} />
              </Link>
            </section>
          )}
          <section id="market">
            <div className="e-section-heading">
              <div>
                <span className="eyebrow">
                  {tr(
                    "TRANSAKSI DI PASAR WILAYAH",
                    "TRADE AT THE REGIONAL MARKET",
                  )}
                </span>
                <h2>
                  {tr(
                    "Satu pasar. Dua tujuan yang jelas.",
                    "One market. Two clear goals.",
                  )}
                </h2>
              </div>
            </div>
            <EconomyMarketplace
              view={view}
              actor={actor}
              region={region}
              commodity={commodity}
              side={side}
              en={en}
              busy={busy || nusa.working}
              ready={
                !offline &&
                loadedMarket?.region === region &&
                loadedMarket?.commodity === commodity
              }
              onActor={setActor}
              onRegion={(value) => {
                setRegion(value);
                setDestination("");
              }}
              onCommodity={setCommodity}
              onSide={setSide}
              item={item}
              onOrder={(payload, success) => action("orders", payload, success)}
            />
            <details className={flow.history}>
              <summary>
                <span>
                  {tr(
                    "Pesanan, penawaran & transaksi milikmu",
                    "Your requests, listings & trades",
                  )}
                </span>
                <span>
                  {view.my_orders?.filter((o) => o.status === "open").length ||
                    0}{" "}
                  {tr("menunggu", "waiting")}
                </span>
              </summary>
              {view.authenticated && (
                <div className="e-panel e-table-panel">
                  <div className="e-panel-heading">
                    <h3>{tr("Status transaksi", "Trade status")}</h3>
                    <span className="e-tag">
                      {view.my_orders?.filter((o) => o.status === "open")
                        .length || 0}{" "}
                      {tr("aktif", "open")}
                    </span>
                  </div>
                  <div className="e-table-scroll">
                    <table>
                      <thead>
                        <tr>
                          {[
                            tr("Akun / komoditas", "Account / commodity"),
                            tr("Wilayah", "Region"),
                            tr("Jenis", "Side"),
                            tr("Harga", "Price"),
                            tr("Belum terisi", "Unfilled"),
                            "Status",
                            "",
                          ].map((v, i) => (
                            <th key={i}>{v}</th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {view.my_orders?.slice(0, 8).map((o) => (
                          <tr key={o.id}>
                            <td>
                              <strong>{item(o.commodity || "")}</strong>
                              <small>
                                {
                                  view.actors?.find((a) => a.id === o.actor_id)
                                    ?.name
                                }
                              </small>
                            </td>
                            <td>{regionName(o.region_id || "")}</td>
                            <td>
                              {o.side === "buy"
                                ? tr("Beli", "Buy")
                                : tr("Jual", "Sell")}
                            </td>
                            <td>{n(o.price_minor)}</td>
                            <td>
                              {o.remaining} / {o.quantity}
                            </td>
                            <td>
                              <span className="e-status">
                                {o.status === "open"
                                  ? o.side === "sell"
                                    ? tr(
                                        "Menunggu pembeli",
                                        "Waiting for a buyer",
                                      )
                                    : tr(
                                        "Menunggu penjual",
                                        "Waiting for a seller",
                                      )
                                  : o.status === "filled"
                                    ? o.side === "sell"
                                      ? tr("Terjual", "Sold")
                                      : tr("Terbeli", "Bought")
                                    : o.remaining < o.quantity
                                      ? tr(
                                          "Sebagian terisi; sisa batal",
                                          "Part filled; rest cancelled",
                                        )
                                      : tr(
                                          "Batal / tidak terisi",
                                          "Cancelled / unfilled",
                                        )}
                              </span>
                            </td>
                            <td>
                              {o.status === "open" && (
                                <button
                                  className="e-text-button"
                                  disabled={busy}
                                  onClick={() =>
                                    void action(
                                      "cancel",
                                      { kind: "order", id: o.id },
                                      tr(
                                        "Pesanan atau penawaran dibatalkan; dana atau barangnya kembali tersedia.",
                                        "Request or listing cancelled; the funds or goods are available again.",
                                      ),
                                    )
                                  }
                                >
                                  {tr("Batalkan", "Cancel")}
                                </button>
                              )}
                            </td>
                          </tr>
                        ))}
                        {!view.my_orders?.length && (
                          <tr>
                            <td colSpan={7} className="e-empty">
                              {tr(
                                "Belum ada order. Mulai dari pasar di atas.",
                                "No orders yet. Start with the market above.",
                              )}
                            </td>
                          </tr>
                        )}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
            </details>
          </section>
          <details
            id="business"
            className={flow.secondary}
            open={!!expanded.business}
            onToggle={(event) => {
              const open = event.currentTarget.open;
              setExpanded((previous) =>
                previous.business === open
                  ? previous
                  : { ...previous, business: open },
              );
            }}
          >
            <summary>
              <Factory size={24} />
              <div>
                <strong>
                  {tr(
                    "Kelola usaha & cari pekerjaan",
                    "Manage business & find work",
                  )}
                </strong>
                <p>
                  {tr(
                    "Produksi, modal usaha, dan kontrak kerja.",
                    "Production, business capital and work contracts.",
                  )}
                </p>
              </div>
              <ChevronRight size={19} />
            </summary>
            <div className={flow.secondaryBody}>
              <div className="e-section-heading">
                <div>
                  <span className="eyebrow">
                    {tr("HASILKAN NILAI", "CREATE VALUE")}
                  </span>
                  <h2>
                    {tr(
                      "Bangun usaha, atau mulai bekerja.",
                      "Build a business, or get to work.",
                    )}
                  </h2>
                </div>
                <span className="e-muted">
                  {tr(
                    "Waktu nyata · tetap berjalan saat offline",
                    "Real time · continues while you’re offline",
                  )}
                </span>
              </div>
              <div className="e-business-grid">
                <div className="e-panel">
                  <div className="e-panel-heading">
                    <h3>
                      <Building2 size={18} />
                      {tr("Usaha milikmu", "Your businesses")}
                    </h3>
                  </div>
                  {view.authenticated ? (
                    <>
                      {myBusinesses.length > 0 && (
                        <div className="e-business-cards">
                          {myBusinesses.map((b) => {
                            const report = view.reports?.find(
                                (r) => r.actor_id === b.id,
                              ),
                              a = view.actors?.find((a) => a.id === b.id);
                            return (
                              <button
                                className={actor === b.id ? "selected" : ""}
                                key={b.id}
                                onClick={() => setActor(b.id)}
                              >
                                <span>
                                  <Factory size={19} />
                                  <strong>{b.name}</strong>
                                  <small>{item(b.recipe)}</small>
                                </span>
                                <strong>
                                  {n(a?.balance_minor || 0)} <small>NUS</small>
                                </strong>
                                {report && (
                                  <small>
                                    {tr("Margin penjualan", "Sales margin")}:{" "}
                                    {n(
                                      report.sales_net_minor -
                                        report.cogs_minor,
                                    )}{" "}
                                    NUS · {tr("Aset stok", "Inventory")}:{" "}
                                    {n(report.inventory_value_minor)} NUS
                                  </small>
                                )}
                              </button>
                            );
                          })}
                        </div>
                      )}
                      {myBusinesses.length < 3 && (
                        <form
                          className="e-create-business"
                          onSubmit={(e) =>
                            submit(
                              e,
                              () =>
                                void action(
                                  "businesses",
                                  {
                                    name: businessName.trim(),
                                    region_id: region,
                                    recipe,
                                  },
                                  tr(
                                    "Usaha didirikan dengan modal 1.000 NUS.",
                                    "Business created with 1,000 NUS in capital.",
                                  ),
                                ),
                            )
                          }
                        >
                          <h4>
                            {tr("Dirikan usaha baru", "Start a new business")}
                          </h4>
                          <label>
                            {tr("Nama usaha", "Business name")}
                            <input
                              required
                              maxLength={60}
                              value={businessName}
                              onChange={(e) => setBusinessName(e.target.value)}
                              placeholder={tr(
                                "Contoh: Tani Sumberjati",
                                "e.g. Sumberjati Farm",
                              )}
                            />
                          </label>
                          <div className="e-two-fields">
                            <label>
                              {tr("Komoditas produksi", "Production commodity")}
                              <select
                                value={recipe}
                                onChange={(e) => setRecipe(e.target.value)}
                              >
                                {view.rules.recipes.map((r) => (
                                  <option key={r.code} value={r.code}>
                                    {item(r.code)}
                                  </option>
                                ))}
                              </select>
                            </label>
                            <label>
                              {tr("Lokasi usaha", "Business location")}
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
                          </div>
                          <p className="e-footnote">
                            {tr(
                              "1.000 NUS menjadi modal usaha; 100 NUS biaya pendaftaran masuk ke kas wilayah. Maksimal 3 usaha per karakter.",
                              "1,000 NUS becomes business capital; a 100 NUS registration fee goes to the public treasury. Up to 3 businesses per character.",
                            )}
                          </p>
                          <button className="button secondary" disabled={busy}>
                            {tr(
                              "Dirikan usaha · 1.100 NUS",
                              "Start business · 1,100 NUS",
                            )}
                            <ArrowRight size={16} />
                          </button>
                        </form>
                      )}
                    </>
                  ) : (
                    <p className="e-empty">
                      {tr(
                        "Usaha baru akan terhubung ke karaktermu.",
                        "Your new businesses will be linked to your character.",
                      )}
                    </p>
                  )}
                </div>
                <div className="e-panel">
                  <div className="e-panel-heading">
                    <h3>
                      <Factory size={18} />
                      {tr("Produksi & tenaga kerja", "Production & labor")}
                    </h3>
                  </div>
                  {business && recipeDetails ? (
                    <>
                      <h4>
                        {business.name} · {item(business.recipe)}
                      </h4>
                      <div className="e-recipe">
                        <span>
                          {recipeDetails.input
                            ? `${recipeDetails.input_quantity} ${item(recipeDetails.input)}`
                            : recipeDetails.water
                              ? `${recipeDetails.water} ${tr("air + akses lahan", "water + land access")}`
                              : `${recipeDetails.forest} ${tr("sumber daya hutan", "forest resources")}`}
                        </span>
                        <ArrowRight size={18} />
                        <strong>
                          {tr("hingga", "up to")} {recipeDetails.output}{" "}
                          {item(business.recipe)}
                        </strong>
                      </div>
                      <p className="e-footnote">
                        {recipeDetails.duration_seconds / 60}{" "}
                        {tr("menit", "minutes")} / {tr("pekerjaan", "job")} ·{" "}
                        {recipeDetails.wage_minor} NUS{" "}
                        {tr(
                          "upah per batch. Hasil dipengaruhi kondisi wilayah.",
                          "wage per batch. Output depends on regional conditions.",
                        )}
                      </p>
                      <form
                        onSubmit={(e) =>
                          submit(
                            e,
                            () =>
                              void action(
                                "production",
                                { business_id: business.id, batches },
                                tr(
                                  "Produksi dimulai. Bahan, kapasitas, dan upah sudah direservasi.",
                                  "Production started. Inputs, capacity and wages are reserved.",
                                ),
                              ),
                          )
                        }
                      >
                        <label>
                          {tr("Jumlah batch", "Batches")}
                          <input
                            type="number"
                            required
                            min={1}
                            max={business.facility_capacity}
                            value={batches}
                            onChange={(e) => setBatches(Number(e.target.value))}
                          />
                        </label>
                        <button className="button primary" disabled={busy}>
                          {tr("Mulai produksi", "Start production")}
                          <ArrowRight size={16} />
                        </button>
                      </form>
                      <form
                        className="e-capital"
                        onSubmit={(e) =>
                          submit(
                            e,
                            () =>
                              void action(
                                "capital",
                                {
                                  from_actor_id: view.player_id,
                                  to_actor_id: business.id,
                                  amount_minor: capital,
                                },
                                tr(
                                  "Modal dipindahkan dari dompet pribadi ke usaha.",
                                  "Capital transferred from your wallet to your business.",
                                ),
                              ),
                          )
                        }
                      >
                        <label>
                          {tr("Tambah modal (NUS)", "Add capital (NUS)")}
                          <input
                            type="number"
                            min={1}
                            max={1000000000}
                            value={capital}
                            onChange={(e) => setCapital(Number(e.target.value))}
                          />
                        </label>
                        <button className="e-text-button" disabled={busy}>
                          {tr("Pindahkan", "Transfer")}
                        </button>
                      </form>
                    </>
                  ) : (
                    <p className="e-empty">
                      {tr(
                        "Pilih kartu usaha untuk mengatur produksi. Bahan harus tersedia di lokasi usaha.",
                        "Select a business card to manage production. Inputs must be available at its location.",
                      )}
                    </p>
                  )}
                  <div className="e-work">
                    <div>
                      <span className="e-tag">
                        {tr("KONTRAK KERJA", "WORK CONTRACT")}
                      </span>
                      <h4>
                        {tr(
                          "Bantu produsen setempat.",
                          "Help a local producer.",
                        )}
                      </h4>
                      <p>
                        {view.rules.work_wage_minor} NUS ·{" "}
                        {view.rules.work_seconds / 60}{" "}
                        {tr(
                          "menit · 25 energi · dapat diulang setelah selesai. Energi pulih saat tidak bekerja.",
                          "minutes · 25 energy · repeat after finishing. Energy recovers when you are not working.",
                        )}
                      </p>
                    </div>
                    {view.authenticated && (
                      <button
                        className="button secondary"
                        disabled={
                          busy ||
                          offline ||
                          nusa.working ||
                          nusa.state !== "ready" ||
                          !nusa.life ||
                          nusa.life.busy ||
                          (nusa.life.profile[0]?.energy ?? 0) < 25 ||
                          !!view.work?.some(
                            (w) =>
                              w.status === "running" ||
                              (view.rules.work_cooldown_seconds > 0 &&
                                Date.parse(w.starts_at) >
                                  now +
                                    offset -
                                    view.rules.work_cooldown_seconds * 1000),
                          )
                        }
                        onClick={() => {
                          const home = view.actors?.find(
                            (a) => a.id === view.player_id,
                          )?.region_id;
                          const employer = view.businesses.find(
                            (b) =>
                              b.npc &&
                              b.recipe === "GRAIN" &&
                              b.region_id === home,
                          );
                          if (employer)
                            void action(
                              "work",
                              { employer_id: employer.id },
                              tr(
                                "Pekerjaan diterima. Upah sudah diamankan oleh pemberi kerja.",
                                "Work accepted. Your employer has reserved the wage.",
                              ),
                            );
                        }}
                      >
                        {tr("Ambil pekerjaan", "Take a job")}
                        <ArrowRight size={16} />
                      </button>
                    )}
                  </div>
                  {view.work?.slice(0, 1).map((w) => (
                    <div className="e-job" key={w.id}>
                      <Users size={17} />
                      <span>
                        {tr("Kontrak kerja", "Work contract")}
                        <small>
                          {status(w.status)} ·{" "}
                          {w.status === "running"
                            ? remaining(w.ends_at)
                            : `${w.wage_minor} NUS`}
                        </small>
                      </span>
                    </div>
                  ))}
                </div>
              </div>
              {activeJobs.length > 0 && (
                <div className="e-panel e-job-list">
                  <h3>{tr("Produksi berjalan", "Production in progress")}</h3>
                  {activeJobs.map((j) => (
                    <div className="e-job" key={j.id}>
                      <Clock3 size={18} />
                      <span>
                        <strong>
                          {item(j.recipe)} · {j.batches} batch
                        </strong>
                        <small>
                          {j.output_quantity} {tr("unit hasil", "output units")}{" "}
                          · {remaining(j.finish_at)}
                        </small>
                      </span>
                      <button
                        className="e-text-button"
                        disabled={
                          busy || Date.parse(j.finish_at) <= now + offset
                        }
                        onClick={() =>
                          void action(
                            "cancel",
                            { kind: "production", id: j.id },
                            tr(
                              "Produksi dibatalkan. Bahan dan upah dikembalikan; air/hutan yang terpakai tetap dikonsumsi.",
                              "Production cancelled. Inputs and wages refunded; used water/forest remains consumed.",
                            ),
                          )
                        }
                      >
                        {tr("Batalkan", "Cancel")}
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </details>
          <details
            id="logistics"
            className={flow.secondary}
            open={!!expanded.logistics}
            onToggle={(event) => {
              const open = event.currentTarget.open;
              setExpanded((previous) =>
                previous.logistics === open
                  ? previous
                  : { ...previous, logistics: open },
              );
            }}
          >
            <summary>
              <Truck size={24} />
              <div>
                <strong>
                  {tr(
                    "Kirim barang antarwilayah",
                    "Ship goods between regions",
                  )}
                </strong>
                <p>
                  {tr(
                    "Gunakan ketika barang perlu dipindahkan dari desa asalnya.",
                    "Use this when goods need to move from their current village.",
                  )}
                </p>
              </div>
              <ChevronRight size={19} />
            </summary>
            <div className={flow.secondaryBody}>
              <div className="e-section-heading">
                <div>
                  <span className="eyebrow">
                    {tr("HUBUNGKAN WILAYAH", "CONNECT REGIONS")}
                  </span>
                  <h2>
                    {tr(
                      "Barang bergerak. Peluang berkembang.",
                      "Goods move. Opportunities grow.",
                    )}
                  </h2>
                </div>
                <Truck size={23} />
              </div>
              <div className="e-logistics-grid">
                <div className="e-panel">
                  <div className="e-panel-heading">
                    <h3>{tr("Buat pengiriman", "Create a shipment")}</h3>
                    <span className="e-tag">{current?.name}</span>
                  </div>
                  <p className="e-footnote">
                    {tr(
                      "Barang yang dibeli tetap berada di pasar asal. Kirim milik akun yang dipilih ke wilayah tujuan.",
                      "Purchased goods stay at their original market. Ship the selected account’s goods to their destination.",
                    )}
                  </p>
                  {view.authenticated ? (
                    <form
                      onSubmit={(e) =>
                        submit(e, () => {
                          if (route)
                            void action(
                              "shipments",
                              {
                                actor_id: actor,
                                route_id: route.id,
                                commodity,
                                quantity: shipQuantity,
                                route_version: route.version,
                              },
                              tr(
                                "Barang berangkat dan biaya logistik telah dibayar.",
                                "Shipment departed and freight was paid.",
                              ),
                            );
                        })
                      }
                    >
                      <label>
                        {tr("Akun pengirim", "Sender account")}
                        <select
                          value={actor}
                          onChange={(e) => setActor(e.target.value)}
                        >
                          {view.actors?.map((a) => (
                            <option key={a.id} value={a.id}>
                              {a.name}
                            </option>
                          ))}
                        </select>
                      </label>
                      <div className="e-two-fields">
                        <label>
                          {tr("Wilayah asal barang", "Goods origin")}
                          <select
                            value={region}
                            onChange={(e) => {
                              setRegion(e.target.value);
                              setDestination("");
                            }}
                          >
                            {view.regions.map((r) => (
                              <option key={r.id} value={r.id}>
                                {r.name}
                              </option>
                            ))}
                          </select>
                        </label>
                        <label>
                          {tr("Barang yang dikirim", "Goods to ship")}
                          <select
                            value={commodity}
                            onChange={(e) => setCommodity(e.target.value)}
                          >
                            {view.rules.recipes.map((r) => (
                              <option key={r.code} value={r.code}>
                                {item(r.code)}
                              </option>
                            ))}
                          </select>
                        </label>
                      </div>
                      <div className="e-two-fields">
                        <label>
                          {tr("Tujuan", "Destination")}
                          <select
                            value={destination}
                            onChange={(e) => setDestination(e.target.value)}
                            required
                          >
                            <option value="">
                              {tr("Pilih tujuan", "Choose destination")}
                            </option>
                            {view.regions
                              .filter((r) => r.id !== region)
                              .map((r) => (
                                <option key={r.id} value={r.id}>
                                  {r.name}
                                </option>
                              ))}
                          </select>
                        </label>
                        <label>
                          {tr("Jumlah", "Quantity")} · {item(commodity)}
                          <input
                            type="number"
                            required
                            min={1}
                            max={100000}
                            value={shipQuantity}
                            onChange={(e) =>
                              setShipQuantity(Number(e.target.value))
                            }
                          />
                        </label>
                      </div>
                      <div className="e-order-estimate">
                        <span>{tr("Estimasi biaya", "Estimated freight")}</span>
                        <strong>{route ? n(routeCost) : "—"} NUS</strong>
                      </div>
                      <p className="e-footnote">
                        {route
                          ? `${route.duration_seconds / 60} ${tr("menit", "minutes")} · ${tr("Stok tersedia", "Available stock")}: ${available} · ${tr("Versi rute", "Route version")} ${route.version}`
                          : tr(
                              "Pilih tujuan untuk melihat rute dan estimasi biaya.",
                              "Choose a destination to see the route and estimated cost.",
                            )}
                      </p>
                      <button
                        className="button primary"
                        disabled={
                          busy ||
                          !route ||
                          shipQuantity < 1 ||
                          shipQuantity > available ||
                          routeCost > (selectedActor?.balance_minor || 0)
                        }
                      >
                        {tr("Kirim barang", "Ship goods")}
                        <Truck size={16} />
                      </button>
                    </form>
                  ) : (
                    <p className="e-empty">
                      {tr(
                        "Masuk dan buat karakter untuk mengirim barang.",
                        "Sign in and create a character to ship goods.",
                      )}
                    </p>
                  )}
                </div>
                <aside className={"e-panel " + flow.shippingHelp}>
                  <h3>
                    {tr(
                      "Kapan perlu mengirim barang?",
                      "When do you need shipping?",
                    )}
                  </h3>
                  <ol>
                    <li>
                      {tr(
                        "Pembelian dan hasil panen disimpan di lokasi barangnya.",
                        "Purchases and harvests stay at their goods location.",
                      )}
                    </li>
                    <li>
                      {tr(
                        "Untuk menjual di wilayah lain, pilih akun, asal barang, lalu tujuan.",
                        "To sell in another region, choose the owner, goods origin and destination.",
                      )}
                    </li>
                    <li>
                      {tr(
                        "Selama perjalanan barang belum bisa dijual. Setelah tiba, pilih pasar tujuan untuk menjualnya.",
                        "In-transit goods cannot be sold. Once delivered, choose the destination market to sell them.",
                      )}
                    </li>
                  </ol>
                  <a href="#market">
                    {tr(
                      "Lihat lokasi barangmu di pasar",
                      "Check your goods locations at the market",
                    )}{" "}
                    →
                  </a>
                </aside>
              </div>
              {!!view.shipments?.length && (
                <div className="e-panel e-job-list">
                  <h3>{tr("Pengiriman milikmu", "Your shipments")}</h3>
                  {view.shipments.slice(0, 5).map((s) => (
                    <div className="e-job" key={s.id}>
                      <Truck size={18} />
                      <span>
                        <strong>
                          {s.quantity} {item(s.commodity)} ·{" "}
                          {regionName(s.source_id)} →{" "}
                          {regionName(s.destination_id)}
                        </strong>
                        <small>
                          {status(s.status)} ·{" "}
                          {s.status === "in_transit"
                            ? remaining(s.arrives_at)
                            : `${n(s.cost_minor)} NUS`}
                        </small>
                      </span>
                      <span className="e-tag">
                        {tr("Rute", "Route")} v{s.route_version}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </details>
          <details
            id="ledger"
            className={flow.secondary}
            open={!!expanded.ledger}
            onToggle={(event) => {
              const open = event.currentTarget.open;
              setExpanded((previous) =>
                previous.ledger === open
                  ? previous
                  : { ...previous, ledger: open },
              );
            }}
          >
            <summary>
              <Wallet size={24} />
              <div>
                <strong>
                  {tr(
                    "Riwayat uang & ekonomi wilayah",
                    "Money history & regional economy",
                  )}
                </strong>
                <p>
                  {tr(
                    "Periksa pemasukan, pengeluaran dan keadaan ekonomi bersama.",
                    "Check income, spending and the shared economy.",
                  )}
                </p>
              </div>
              <ChevronRight size={19} />
            </summary>
            <div className={flow.secondaryBody}>
              <div className="e-section-heading">
                <div>
                  <span className="eyebrow">
                    {tr(
                      "JEJAK YANG BISA DIPERIKSA",
                      "A RECORD YOU CAN INSPECT",
                    )}
                  </span>
                  <h2>
                    {tr("Ke mana uang mengalir?", "Where does the money go?")}
                  </h2>
                </div>
                <span className="e-muted">
                  {n(view.summary.journal_count)}{" "}
                  {tr("jurnal tersimpan", "journals recorded")}
                </span>
              </div>
              <div className="e-public-grid">
                {view.regions.map((r) => (
                  <article key={r.id} className="e-panel">
                    <span className="e-tag">
                      <Landmark size={14} />
                      {r.name}
                    </span>
                    <h3>
                      {n(r.treasury_minor)} <small>NUS</small>
                    </h3>
                    <p>
                      {tr(
                        "Alokasi publik tersedia",
                        "Available public allocation",
                      )}
                    </p>
                    <div className="e-coverage">
                      <span>
                        {tr(
                          "Konsumsi pangan terakhir",
                          "Last food consumption",
                        )}
                      </span>
                      <strong>
                        {r.tick_no > view.summary.activation_tick
                          ? `${r.food_consumed} / ${r.food_demand}`
                          : "—"}
                      </strong>
                    </div>
                    <p className="e-footnote">
                      {r.tick_no > view.summary.activation_tick
                        ? `${r.food_coverage_bp / 100}% ${tr("kebutuhan terpenuhi", "of demand met")}`
                        : tr(
                            "Menunggu tick ekonomi pertama.",
                            "Awaiting the first economic tick.",
                          )}
                    </p>
                  </article>
                ))}
              </div>
              {view.authenticated && (
                <div className="e-panel e-table-panel">
                  <div className="e-panel-heading">
                    <h3>{tr("Mutasi akunmu", "Your account activity")}</h3>
                    <BookOpen size={18} />
                  </div>
                  <div className="e-table-scroll">
                    <table>
                      <thead>
                        <tr>
                          <th>{tr("Waktu", "Time")}</th>
                          <th>{tr("Transaksi", "Transaction")}</th>
                          <th>{tr("Akun", "Account")}</th>
                          <th>{tr("Perubahan", "Change")}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {view.ledger?.slice(0, 12).map((l, i) => (
                          <tr key={`${l.id}:${i}`}>
                            <td>
                              {new Date(l.created_at).toLocaleString(
                                en ? "en-GB" : "id-ID",
                                { dateStyle: "short", timeStyle: "short" },
                              )}
                            </td>
                            <td>
                              <strong>
                                {reasons[l.reason]?.[en ? 1 : 0] ||
                                  l.reason.toLowerCase().replaceAll("_", " ")}
                              </strong>
                              <small>
                                {l.purpose.startsWith("escrow:")
                                  ? tr("Dana reservasi", "Reserved funds")
                                  : tr("Kas tersedia", "Available cash")}
                              </small>
                            </td>
                            <td>
                              {
                                view.actors?.find((a) => a.id === l.actor_id)
                                  ?.name
                              }
                            </td>
                            <td
                              className={
                                l.amount_minor > 0 ? "e-positive" : "e-negative"
                              }
                            >
                              {l.amount_minor > 0 ? "+" : ""}
                              {n(l.amount_minor)} NUS
                            </td>
                          </tr>
                        ))}
                        {!view.ledger?.length && (
                          <tr>
                            <td colSpan={4} className="e-empty">
                              {tr("Belum ada mutasi.", "No activity yet.")}
                            </td>
                          </tr>
                        )}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
              <div className="e-business-grid e-fiscal">
                <div className="e-panel">
                  <div className="e-panel-heading">
                    <h3>
                      <Landmark size={18} />
                      {tr(
                        "Bangun jalan bersama",
                        "Build better roads together",
                      )}
                    </h3>
                    <span className="e-tag">NPC caretaker</span>
                  </div>
                  <p className="e-footnote">
                    {tr(
                      "Warga mengusulkan rute di domisilinya. Pengelola NPC memeriksa kas, anggaran, material, tenaga kerja, dan konflik kepentingan sebelum mendanai konstruksi.",
                      "Residents propose a route in their home region. The NPC caretaker checks cash, budget, materials, labor and conflicts before funding construction.",
                    )}
                  </p>
                  {view.governance_enabled ? (
                    <p className="e-footnote">
                      {tr(
                        "Usulan dan pembangunan publik sekarang dikelola melalui musyawarah, anggaran, dan pengadaan v0.4.",
                        "Public proposals now follow v0.4 deliberation, budgets and procurement.",
                      )}{" "}
                      <Link href="/governance">
                        {tr("Buka Pemerintahan →", "Open Governance →")}
                      </Link>
                    </p>
                  ) : view.authenticated ? (
                    <form
                      onSubmit={(e) =>
                        submit(e, () => {
                          const form = e.currentTarget;
                          const routeID = new FormData(form).get("route_id");
                          if (typeof routeID === "string")
                            void action(
                              "public-projects",
                              { route_id: routeID },
                              tr(
                                "Proyek didanai dan konstruksi dimulai. Dana yang tidak terpakai akan dikembalikan ke kas.",
                                "Project funded and construction started. Unused funds return to the treasury.",
                              ),
                            );
                        })
                      }
                    >
                      <label>
                        {tr(
                          "Rute dari domisili",
                          "Route from your home region",
                        )}
                        <select name="route_id" required defaultValue="">
                          <option value="">
                            {tr("Pilih rute jalan", "Choose a road route")}
                          </option>
                          {view.routes
                            .filter(
                              (r) =>
                                r.source_id ===
                                  view.actors?.find(
                                    (a) => a.id === view.player_id,
                                  )?.region_id && r.infrastructure < 90,
                            )
                            .map((r) => (
                              <option key={r.id} value={r.id}>
                                {regionName(r.source_id)} →{" "}
                                {regionName(r.destination_id)} ·{" "}
                                {r.infrastructure}/100
                              </option>
                            ))}
                        </select>
                      </label>
                      <p className="e-footnote">
                        20 LUMBER · 10 TOOLS · 80{" "}
                        {tr("tenaga kerja", "labor units")} · 60{" "}
                        {tr("menit", "minutes")}
                        <br />
                        {tr(
                          "Plafon komitmen 20.000 NUS dari kas publik; upah 400 NUS. Satu proyek per wilayah per 24 jam nyata.",
                          "20,000 NUS ceiling from public funds; 400 NUS wages. One project per region per 24 real hours.",
                        )}
                      </p>
                      <button
                        className="button secondary"
                        disabled={busy || offline}
                      >
                        {tr(
                          "Usulkan perbaikan jalan",
                          "Propose a road upgrade",
                        )}
                        <ArrowRight size={16} />
                      </button>
                    </form>
                  ) : (
                    <p className="e-empty">
                      {tr(
                        "Buat profil untuk mengusulkan proyek di wilayahmu.",
                        "Create a profile to propose a project in your region.",
                      )}
                    </p>
                  )}
                  {view.public_projects.map((p) => (
                    <div className="e-job" key={p.id}>
                      <Landmark size={17} />
                      <span>
                        <strong>
                          {regionName(p.region_id)} ·{" "}
                          {tr("Perbaikan jalan", "Road upgrade")}
                        </strong>
                        <small>
                          {p.status === "construction"
                            ? remaining(p.finish_at)
                            : status(p.status)}{" "}
                          · {n(p.spent_minor)} NUS {tr("terbayar", "paid")}
                        </small>
                      </span>
                    </div>
                  ))}
                </div>
                <div className="e-panel e-inspector">
                  <div className="e-panel-heading">
                    <h3>
                      <ShieldCheck size={18} />
                      {tr("Kesehatan ekonomi", "Economic health")}
                    </h3>
                    <span className="e-tag">
                      {view.inspector.unbalanced_journals +
                        view.inspector.balance_mismatches +
                        view.inspector.inventory_mismatches ===
                      0
                        ? tr("Audit seimbang", "Audit balanced")
                        : tr("Perlu diperiksa", "Needs review")}
                    </span>
                  </div>
                  <dl>
                    <div>
                      <dt>
                        {tr("Indeks harga konsumen", "Consumer price index")}
                      </dt>
                      <dd>
                        {n(view.cpi.index_bp / 100)}{" "}
                        <small>
                          {view.cpi.stale
                            ? tr("referensi lama", "stale reference")
                            : tr("teramati", "observed")}
                        </small>
                      </dd>
                    </div>
                    <div>
                      <dt>
                        {tr("Likuiditas sektor NPC", "NPC sector liquidity")}
                      </dt>
                      <dd>{n(view.inspector.npc_liquidity_minor)} NUS</dd>
                    </div>
                    <div>
                      <dt>
                        {tr(
                          "Perputaran perdagangan · 4 tick",
                          "Trade velocity · 4 ticks",
                        )}
                      </dt>
                      <dd>{n(view.inspector.trade_velocity_bp / 10000)}×</dd>
                    </div>
                    <div>
                      <dt>
                        {tr(
                          "Komitmen anggaran aktif",
                          "Outstanding public commitments",
                        )}
                      </dt>
                      <dd>{n(view.inspector.public_committed_minor)} NUS</dd>
                    </div>
                    <div>
                      <dt>
                        {tr(
                          "Belanja publik terselesaikan",
                          "Settled public spending",
                        )}
                      </dt>
                      <dd>{n(view.inspector.public_spent_minor)} NUS</dd>
                    </div>
                    <div>
                      <dt>
                        {tr(
                          "Selisih audit uang / barang",
                          "Money / goods audit mismatches",
                        )}
                      </dt>
                      <dd>
                        {view.inspector.balance_mismatches} /{" "}
                        {view.inspector.inventory_mismatches}
                      </dd>
                    </div>
                  </dl>
                  <p className="e-footnote">
                    {tr(
                      "CPI memakai bobot tetap FOOD dan VEGETABLE. Tanpa transaksi baru, referensi sebelumnya dipertahankan dan ditandai lama.",
                      "CPI uses fixed FOOD and VEGETABLE weights. Without new trades, the previous reference is retained and marked stale.",
                    )}
                  </p>
                </div>
              </div>
              <details className="e-audit">
                <summary>
                  <ShieldCheck size={17} />
                  {tr(
                    "Aturan & riwayat simulasi",
                    "Rules & simulation history",
                  )}
                  <ChevronRight size={15} />
                </summary>
                <div>
                  <p>
                    {tr(
                      "Saldo uang beredar mencakup dompet, perusahaan, rumah tangga, kas publik, cadangan, dan escrow. Akun kontrol penerbitan dikecualikan. Pajak dan upah adalah perpindahan uang.",
                      "Money supply includes wallets, businesses, households, treasuries, reserve and escrow. The monetary control account is excluded. Taxes and wages transfer money.",
                    )}
                  </p>
                  <p>
                    {tr(
                      "Margin penjualan = penjualan bersih − HPP. Biaya produksi dan ongkos kirim dikapitalisasi dalam nilai stok; kas dan laba merupakan ukuran berbeda.",
                      "Sales margin = net sales − cost of goods sold. Production wages and freight are capitalized in inventory value; cash and profit are different measures.",
                    )}
                  </p>
                  <small>
                    Ruleset {view.rules.version} ·{" "}
                    {tr("Aktif sejak tick", "Active from tick")}{" "}
                    {view.summary.activation_tick} ·{" "}
                    {tr(
                      "Tick dunia setiap 6 jam nyata",
                      "One world tick every 6 real hours",
                    )}
                  </small>
                  {view.ticks.slice(0, 5).map((t) => (
                    <div className="e-hash" key={t.tick_no}>
                      <strong>Tick {t.tick_no}</strong>
                      <span>
                        {t.produced} {tr("unit diproduksi", "units produced")} ·{" "}
                        {t.food_consumed}/{t.food_demand} FOOD ·{" "}
                        {n(t.money_supply_minor)} NUS
                      </span>
                      <code>{t.state_hash}</code>
                    </div>
                  ))}
                </div>
              </details>
              <div className="f-stats e-stats">
                <div>
                  <span className="icon-tile green">
                    <Wallet size={22} />
                  </span>
                  <section>
                    <span>{tr("Dompet pribadi", "Personal wallet")}</span>
                    <strong>
                      {view.authenticated
                        ? n(
                            view.actors?.find((a) => a.id === view.player_id)
                              ?.balance_minor || 0,
                          )
                        : "—"}
                      <small> NUS</small>
                    </strong>
                    <small>
                      {tr(
                        "Terpisah dari kas usaha",
                        "Separate from business funds",
                      )}
                    </small>
                  </section>
                </div>
                <div>
                  <span className="icon-tile gold">
                    <ArrowUpRight size={22} />
                  </span>
                  <section>
                    <span>{tr("Perdagangan dunia", "World trade")}</span>
                    <strong>{n(view.summary.trade_count)}</strong>
                    <small>
                      {n(view.summary.volume_minor)} NUS ·{" "}
                      {tr("nilai transaksi", "traded value")}
                    </small>
                  </section>
                </div>
                <div>
                  <span className="icon-tile blue">
                    <Factory size={22} />
                  </span>
                  <section>
                    <span>{tr("Usaha aktif", "Active businesses")}</span>
                    <strong>
                      {
                        view.businesses.filter((b) => b.status === "active")
                          .length
                      }
                    </strong>
                    <small>
                      {tr("Produsen NPC & pemain", "NPC & player producers")}
                    </small>
                  </section>
                </div>
                <div>
                  <span className="icon-tile green">
                    <Truck size={22} />
                  </span>
                  <section>
                    <span>{tr("Dalam perjalanan", "In transit")}</span>
                    <strong>{n(view.summary.in_transit_count)}</strong>
                    <small>
                      {tr(
                        "Pengiriman barang nyata",
                        "Shipments of real inventory",
                      )}
                    </small>
                  </section>
                </div>
              </div>
            </div>
          </details>
          <footer className="e-footer">
            <span>
              NUSA <strong>v0.3</strong> · Economic Alpha
            </span>
            <span>
              {tr(
                "Satu dunia. Setiap keputusan berarti.",
                "One world. Every decision matters.",
              )}
            </span>
          </footer>
        </main>
      </div>
    </div>
  );
}
