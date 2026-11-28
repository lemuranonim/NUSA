"use client";
import Link from "./localized-link";
import { usePathname } from "next/navigation";
import { useState, type ReactNode } from "react";
import {
  Sprout,
  Compass,
  UserRound,
  Globe2,
  Store,
  Users,
  Landmark,
  Wallet,
  Zap,
  RefreshCw,
  Bell,
  ArrowRight,
  BookOpen,
} from "lucide-react";
import { useNusa } from "./nusa-provider";
import { useActionFeedback } from "../lib/use-action-feedback";
const navigation = [
  { href: "/", id: "Beranda", en: "Home", icon: Compass },
  { href: "/character", id: "Karakter", en: "Character", icon: UserRound },
  { href: "/agriculture", id: "Pertanian", en: "Agriculture", icon: Sprout },
  { href: "/world", id: "Dunia", en: "World", icon: Globe2 },
  { href: "/economy", id: "Ekonomi", en: "Economy", icon: Store },
  { href: "/community", id: "Komunitas", en: "Community", icon: Users },
  { href: "/governance", id: "Pemerintahan", en: "Governance", icon: Landmark },
  { href: "/guide", id: "Panduan", en: "Guide", icon: BookOpen },
];
const sections: Record<string, [string, string, string][]> = {
  "/agriculture": [
    ["#plots", "Petak & tanaman", "Plots & crops"],
    ["#farm-market", "Benih & hasil", "Seeds & harvest"],
    ["#farm-history", "Riwayat kebun", "Farm history"],
  ],
  "/world": [
    ["#atlas", "Atlas wilayah", "Regional atlas"],
    ["#population", "Penduduk & sumber daya", "People & resources"],
    ["#history", "Riwayat dunia", "World history"],
  ],
  "/economy": [
    ["#market", "Pasar & inventory", "Market & inventory"],
    ["#business", "Usaha & pekerjaan", "Business & work"],
    ["#logistics", "Pengiriman", "Shipments"],
    ["#ledger", "Catatan keuangan", "Financial records"],
  ],
  "/community": [
    ["?tab=neighborhood", "Lingkungan", "Neighborhood"],
    ["?tab=organizations", "Organisasi & koperasi", "Organizations & co-ops"],
    ["?tab=events", "Kegiatan bersama", "Community activities"],
    ["?tab=people", "Relasi & reputasi", "Connections & reputation"],
    ["?tab=messages", "Percakapan", "Conversations"],
  ],
  "/governance": [
    ["#elections", "Pemilu", "Elections"],
    ["#proposals", "Musyawarah & proyek", "Deliberation & projects"],
    ["#finance", "Anggaran", "Budget"],
    ["#audit", "Audit publik", "Public audit"],
  ],
};
export function NusaShell({ children }: { children: ReactNode }) {
  const path = usePathname().replace(/^\/(id|en)(?=\/|$)/, "") || "/",
    n = useNusa(),
    en = n.locale === "en",
    tr = (a: string, b: string) => (en ? b : a),
    p = n.life?.profile[0],
    current = navigation.find((x) => x.href === path) || (path === "/operations" ? {href:path,id:"Operasi",en:"Operations",icon:UserRound} : path.startsWith("/account/") || ["/account", "/login", "/register", "/create-character", "/choose-residence"].includes(path) ? {href:"/account",id:"Akun",en:"Account",icon:UserRound} : navigation[0]);
  const [error, setError] = useState("");
  const feedbackRef = useActionFeedback(error);
  const format = (v: number) => v.toLocaleString(en ? "en-US" : "id-ID");
  const personal = n.life?.jobs.find((j) => j.status === "running"),
    work = n.life?.work.find((j) => j.status === "running"),
    volunteer = n.life?.volunteering.find((j) => j.status === "running"),
    publicWork = n.life?.public_work.find((j) => j.status === "running");
  const active = personal || work || volunteer || publicWork;
  const seconds = active?.finish_at
    ? Math.max(0, Math.ceil((Date.parse(active.finish_at) - n.now) / 1000))
    : 0;
  const activity = personal
    ? tr(
        personal.kind === "harvest" ? "Merawat lahan" : "Sesi belajar",
        personal.kind === "harvest" ? "Tending your plot" : "Study session",
      )
    : work
      ? tr("Kontrak pekerjaan", "Work contract")
      : volunteer
        ? volunteer.title
        : tr("Padat karya publik", "Public employment");
  return (
    <div className="unified foundation">
      <a className="f-skip" href="#nusa-content">
        {tr("Ke konten utama", "Skip to main content")}
      </a>
      <aside className="sidebar u-sidebar">
        <Link className="brand" href="/">
          <span className="brand-mark">
            <Sprout size={28} />
          </span>
          <span>
            NUSA
            <small>
              {tr("SATU DUNIA, BANYAK CERITA", "ONE WORLD, MANY STORIES")}
            </small>
          </span>
        </Link>
        <div className="nav-label">
          {tr("CERITAMU DI NUSA", "YOUR LIFE IN NUSA")}
        </div>
        <nav aria-label={tr("Navigasi utama", "Main navigation")}>
          {navigation.map((x) => (
            <Link
              key={x.href}
              href={x.href}
              className={`nav-item ${path === x.href ? "active" : ""}`}
              aria-label={tr(x.id, x.en)}
              aria-current={path === x.href ? "page" : undefined}
            >
              <x.icon size={20} />
              <span>{tr(x.id, x.en)}</span>
            </Link>
          ))}
        </nav>
        <div className="u-side-context">
          <span className="tiny-label">
            {tr("RUMAH DAN CERITAMU", "YOUR HOME AND STORY")}
          </span>
          <strong>{p?.region_name || "NUSA"}</strong>
          <small>
            {p
              ? `${p.rt_name} · ${p.rw_name}`
              : tr(
                  "Satu karakter. Satu dunia bersama.",
                  "One character. One shared world.",
                )}
          </small>
          <Link href="/character">
            {p?.name || tr("Mulai ceritamu", "Start your story")}
            <ArrowRight size={14} />
          </Link>
        </div>
        <div className="sidebar-locale">
          <span>Bahasa / Language</span>
          <button
            aria-label={tr("Ganti bahasa", "Change language")}
            onClick={() => n.setLocale(en ? "id" : "en")}
          >
            {en ? "EN" : "ID"}
          </button>
        </div>
      </aside>
      <div className="u-main">
        <header className="topbar u-topbar">
          <div className="breadcrumb">
            Nusa <span>›</span>
            <strong>{tr(current.id, current.en)}</strong>
          </div>
          <div className="topbar-right">
            <span
              className={`live-indicator ${n.state === "offline" ? "is-offline" : ""}`}
            >
              <i />
              {tr(
                n.state === "offline" ? "Koneksi terputus" : "Dunia terhubung",
                n.state === "offline" ? "Disconnected" : "World connected",
              )}
            </span>
            <button
              className="f-refresh"
              aria-label={tr("Perbarui semuanya", "Refresh everything")}
              onClick={() => {
                void n.refresh();
                window.dispatchEvent(new Event("nusa:refresh"));
              }}
            >
              <RefreshCw size={16} />
            </button>
            <Link
              href="/community?tab=people#notifications"
              aria-label={tr("Notifikasi", "Notifications")}
            >
              <Bell size={18} />
            </Link>
            <Link href="/account">{tr("Akun", "Account")}</Link>
            <span className="u-alpha">{n.economy?.local_onboarding ? tr("ALPHA LOKAL", "LOCAL ALPHA") : "ALPHA"}</span>
          </div>
        </header>
        <div className="u-context">
          <Link href={p ? "/character" : "/#start"} className="u-identity">
            <span className="u-avatar">
              {p?.name.slice(0, 1) || <UserRound size={18} />}
            </span>
            <span>
              <strong>
                {p?.name ||
                  tr(
                    "Selamat datang, calon warga.",
                    "Welcome, future citizen.",
                  )}
              </strong>
              <small>
                {p
                  ? `${p.region_name} · Lv. ${p.level}`
                  : tr(
                      "Mulai sekali, lanjutkan di seluruh Nusa.",
                      "Start once. Continue throughout Nusa.",
                    )}
              </small>
            </span>
          </Link>
          {p && (
            <div className="u-balances">
              <Link href="/economy#ledger">
                <Wallet size={15} />
                <strong>{format(p.wallet_minor)} NUS</strong>
              </Link>
              <Link href="/character#skills">
                <Zap size={15} />
                <strong>{p.energy}/100</strong>
                <small>{format(p.xp)} XP</small>
              </Link>
            </div>
          )}
          <label className="u-region-label">
            <Globe2 size={15} />
            <span>{tr("Kunjungi wilayah", "Explore region")}</span>
            <select
              aria-label={tr("Wilayah yang dikunjungi", "Region to explore")}
              value={n.region}
              onChange={(e) => n.setRegion(e.target.value)}
            >
              <option value="" disabled>
                {tr("Pilih wilayah", "Choose a region")}
              </option>
              {n.economy?.regions.map((r) => (
                <option value={r.id} key={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </label>
        </div>
        {active && (
          <div className="u-global-activity">
            <Zap size={14} />
            <strong>{activity}</strong>
            <span>
              {seconds
                ? `${Math.floor(seconds / 60)}m ${seconds % 60}s`
                : tr("Menunggu verifikasi", "Awaiting verification")}
            </span>
            <Link href="/character#skills">
              {tr("Lihat progres", "View progress")} <ArrowRight size={13} />
            </Link>
          </div>
        )}
        {(sections[path] || []).length > 0 && (
          <nav
            className="u-sections"
            aria-label={tr("Bagian halaman", "Page sections")}
          >
            {sections[path].map(([href, id, english]) => (
              <Link key={href} href={path + href}>
                {tr(id, english)}
              </Link>
            ))}
          </nav>
        )}
        {n.pending && (
          <div className="u-pending" role="status">
            <span>
              {tr(
                "Ada tindakan yang hasilnya belum terkonfirmasi. Periksa dengan key yang sama sebelum tindakan berikutnya.",
                "An action is unconfirmed. Check it using the same key before another action.",
              )}
            </span>
            <button
              disabled={n.working || n.state !== "ready"}
              onClick={() => {
                setError("");
                void n
                  .retry()
                  .then(() => setError(""))
                  .catch(() =>
                    setError(
                      tr(
                        "Hasil belum terkonfirmasi. Coba lagi saat koneksi pulih.",
                        "Still unconfirmed. Retry when the connection returns.",
                      ),
                    ),
                  );
              }}
            >
              {tr("Periksa hasil", "Check result")}
            </button>
            {error && <small ref={feedbackRef} tabIndex={-1} data-action-feedback role="alert" aria-atomic="true">{error}</small>}
          </div>
        )}
        <div id="nusa-content" className="u-body" tabIndex={-1}>
          {n.state === "restricted" && path !== "/guide" ? (
            <main className="u-unavailable">
              <h1>
                {tr(
                  "Karakter belum dapat diakses.",
                  "Your character is unavailable.",
                )}
              </h1>
              <p>
                {tr(
                  "Perbarui sesi sebelum melanjutkan aktivitas.",
                  "Refresh your session before continuing.",
                )}
              </p>
              <button onClick={() => void n.refresh()}>
                {tr("Perbarui", "Refresh")}
              </button>
            </main>
          ) : (
            children
          )}
        </div>
        <footer className="u-footer">
          <span>
            {tr(
              "Satu karakter. Satu progres. Satu dunia Nusa.",
              "One character. One journey. One Nusa world.",
            )}
          </span>
          <span>
            v0.6.0 ·{" "}
            {tr("Waktu nyata, progres tersimpan", "Real time, saved progress")}
          </span>
        </footer>
      </div>
    </div>
  );
}
