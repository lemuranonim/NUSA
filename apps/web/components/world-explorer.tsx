"use client";
import { gameFetch } from "../lib/api-client";
import Link from "./localized-link";
import { usePageAnchor } from "../lib/use-page-anchor";
import { useNusa, notifyWorldChange } from "./nusa-provider";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronRight,
  Clock3,
  Compass,
  Database,
  Droplets,
  Factory,
  Fingerprint,
  Globe2,
  History,
  Info,
  Landmark,
  Leaf,
  LoaderCircle,
  MapPin,
  Radio,
  RefreshCw,
  ShieldCheck,
  Sprout,
  Store,
  Sun,
  Trees,
  Users,
  Waves,
  X,
} from "lucide-react";
import { Landscape } from "./landscape";
import { worldTranslator } from "../lib/world-i18n";
import type {
  RegionOverview,
  TickRecord,
  WorldOverview,
} from "../lib/world-types";

const cohortColors: Record<string, string> = {
  AGRICULTURE: "#71966a",
  TRADE_SERVICES: "#c6aa6b",
  INDUSTRY: "#789994",
  INACTIVE: "#d4d4be",
};
const specialtyIcons: Record<string, typeof Sprout> = {
  agriculture: Sprout,
  plantation: Waves,
  industry: Factory,
  trade: Store,
};

export function WorldExplorer() {
  const {
    locale,
    setLocale,
    region: sharedRegion,
    setRegion: selectRegion,
  } = useNusa();
  const [overview, setOverview] = useState<WorldOverview | null>(null);
  const [regions, setRegions] = useState<RegionOverview[]>([]);
  const [ticks, setTicks] = useState<TickRecord[]>([]);
  const selected =
    regions.find((r) => r.region.id === sharedRegion)?.region.code ||
    "SUMBERJATI";
  const setSelected = (code: string) => {
    const r = regions.find((r) => r.region.code === code);
    if (r) selectRegion(r.region.id);
  };
  const [tab, setTab] = useState<"cohorts" | "resources">("cohorts");
  const [offline, setOffline] = useState(false);
  const [loading, setLoading] = useState(true);
  const [guide, setGuide] = useState(false);
  const [now, setNow] = useState(0);
  const [offset, setOffset] = useState(0);
  const reading = useRef(false);
  usePageAnchor(overview);
  const t = worldTranslator(locale);
  const number = (n: number) =>
    n.toLocaleString(locale === "id" ? "id-ID" : "en-US");
  const date = (v: string) =>
    new Date(v).toLocaleString(locale === "id" ? "id-ID" : "en-GB", {
      dateStyle: "medium",
      timeStyle: "short",
    });
  const load = useCallback(async () => {
    if (reading.current) return;
    reading.current = true;
    setLoading(true);
    try {
      // World and region reads must refer to the same committed state version.
      let done = false;
      for (let attempt = 0; attempt < 3; attempt++) {
        const responses = await Promise.all([
          gameFetch("/v1/worlds/current", { cache: "no-store" }),
          gameFetch("/v1/regions", { cache: "no-store" }),
          gameFetch("/v1/worlds/current/ticks?limit=8", { cache: "no-store" }),
        ]);
        if (responses.some((response) => !response.ok))
          throw new Error("World unavailable");
        const [world, list, history] = await Promise.all([
          responses[0].json() as Promise<WorldOverview>,
          responses[1].json() as Promise<{
            regions: RegionOverview[];
            state_version: number;
          }>,
          responses[2].json() as Promise<{ ticks: TickRecord[] }>,
        ]);
        if (world.world.state_version !== list.state_version) continue;
        setOverview(world);
        setRegions(list.regions);
        setTicks(history.ticks);
        setOffset(Date.parse(world.world.server_time) - Date.now());
        setNow(Date.now());
        setOffline(false);
        done = true;
        break;
      }
      if (!done) throw new Error("State changed during read");
    } catch {
      setOffline(true);
    } finally {
      reading.current = false;
      setLoading(false);
    }
  }, []);
  useEffect(() => {
    const refresh = () => void load();
    window.addEventListener("nusa:refresh", refresh);
    return () => window.removeEventListener("nusa:refresh", refresh);
  }, [load]);

  useEffect(() => {
    void load();
    const poll = setInterval(() => void load(), 15000);
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      clearInterval(poll);
      clearInterval(timer);
    };
  }, [load]);
  useEffect(() => {
    if (!guide) return;
    const previous = document.activeElement as HTMLElement | null;
    const listener = (event: KeyboardEvent) => {
      if (event.key === "Escape") setGuide(false);
      if (event.key === "Tab") {
        const buttons = document.querySelectorAll<HTMLElement>(
          ".f-guide button,.f-guide a",
        );
        const first = buttons[0],
          last = buttons[buttons.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last?.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first?.focus();
        }
      }
    };
    document.addEventListener("keydown", listener);
    return () => {
      document.removeEventListener("keydown", listener);
      previous?.focus();
    };
  }, [guide]);

  const brand = (
    <>
      <span className="brand-mark">
        N<span>•</span>
      </span>
      <span>
        NUSA<small>{t("tagline")}</small>
      </span>
    </>
  );
  if (!overview)
    return (
      <main className="connection">
        <Link href="/" className="brand">
          {brand}
        </Link>
        {offline ? (
          <>
            <h1>{t("unavailable")}</h1>
            <p>{t("unavailableBody")}</p>
            <button
              className="button primary"
              disabled={loading}
              onClick={() => void load()}
            >
              <RefreshCw size={16} />
              {t("retry")}
            </button>
          </>
        ) : (
          <>
            <LoaderCircle className="spin" />
            <p>{t("loading")}</p>
          </>
        )}
      </main>
    );
  const world = overview.world;
  const settlements = regions.filter(({ region }) =>
    ["village", "urban_village"].includes(region.region_type),
  );
  const current =
    settlements.find(({ region }) => region.code === selected) ||
    settlements[0];
  const districts = regions.filter(
    ({ region }) => region.region_type === "district",
  );
  const province = regions.find(
    ({ region }) => region.region_type === "province",
  );
  const regency = regions.find(
    ({ region }) => region.region_type === "regency",
  );
  const seconds = Math.max(
    0,
    Math.floor((Date.parse(world.next_tick_at) - now - offset) / 1000),
  );
  const countdown = [
    Math.floor(seconds / 3600),
    Math.floor(seconds / 60) % 60,
    seconds % 60,
  ]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
  const byCode = (code: string) =>
    current.resources.find((resource) => resource.resource_code === code);
  const water = byCode("WATER");
  const specialty = current.region.specialty || "agriculture";
  const RegionIcon = specialtyIcons[specialty] || Sprout;

  return (
    <div className="app-shell foundation">
      <div className="main-shell">
        <main id="world-content" className="page-content f-content">
          <div className="u-module-tools">
            <button className="text-button" onClick={() => setGuide(true)}>
              <Info size={15} />
              {t("guide")}
            </button>
          </div>
          <div className="page-heading">
            <div>
              <span className="eyebrow">{t("eyebrow")}</span>
              <h1>{t("title")}</h1>
              <p>{t("subtitle")}</p>
            </div>
            <span className="f-world-stamp">
              <Globe2 size={18} />
              {world.name}
            </span>
          </div>
          {offline && (
            <div className="offline-banner" role="status">
              {t("offline")}. {t("stale")}
              <button onClick={() => void load()}>{t("retry")}</button>
            </div>
          )}
          <div className="f-stats">
            <div>
              <span className="icon-tile green">
                <Users size={22} />
              </span>
              <section>
                <span>{t("npcs")}</span>
                <strong>{number(overview.npc_total)}</strong>
                <small>{t("npcsHint")}</small>
              </section>
            </div>
            <div>
              <span className="icon-tile gold">
                <Landmark size={22} />
              </span>
              <section>
                <span>{t("settlements")}</span>
                <strong>
                  {overview.settlement_count}
                  <small>
                    {" "}
                    / {overview.region_count}{" "}
                    {locale === "id" ? "unit wilayah" : "regional units"}
                  </small>
                </strong>
                <small>{t("settlementsHint")}</small>
              </section>
            </div>
            <div>
              <span className="icon-tile blue">
                <Sun size={22} />
              </span>
              <section>
                <span>{t("worldDay")}</span>
                <strong>
                  {world.last_tick_no + 1}
                  <small>
                    {" "}
                    · {t("tick")} {world.last_tick_no}
                  </small>
                </strong>
                <small>{t("calendar")}</small>
              </section>
            </div>
            <div>
              <span className="icon-tile rose">
                <Clock3 size={22} />
              </span>
              <section>
                <span>{t("interval")}</span>
                <strong>
                  {world.tick_seconds / 3600}
                  <small> {locale === "id" ? "jam" : "hours"}</small>
                </strong>
                <small>{t("intervalHint")}</small>
              </section>
            </div>
          </div>
          <section className="hero f-hero">
            <Landscape className="hero-landscape" />
            <div className="hero-shade" />
            <div className="hero-content">
              <span className="eyebrow">{t("heroTag")}</span>
              <h2>{t("heroTitle")}</h2>
              <p>{t("heroBody")}</p>
              <a className="button cream" href="#atlas">
                {t("explore")}
                <ArrowRight size={16} />
              </a>
            </div>
            <span className="hero-location">
              <MapPin size={14} />
              {province?.region.name} · {regency?.region.name}
            </span>
            <div className="hero-caption">
              <span>NUSA ALPHA</span>
              <strong>{province?.region.name}</strong>
              <small>
                {t("province")} · {number(overview.npc_total)} {t("residents")}
              </small>
            </div>
          </section>

          <section id="atlas" className="f-atlas">
            <div className="section-heading">
              <div>
                <h2>{t("atlasTitle")}</h2>
                <p>{t("atlasBody")}</p>
              </div>
              <span className="small-pill">{t("readOnly")}</span>
            </div>
            <div className="f-atlas-layout">
              <div className="f-hierarchy">
                <div className="f-hierarchy-heading">
                  <span className="icon-tile green">
                    <Landmark size={20} />
                  </span>
                  <span>
                    <small>
                      {t("province")} {province?.region.name}
                    </small>
                    <strong>
                      {t("regency")} {regency?.region.name}
                    </strong>
                  </span>
                </div>
                {districts.map((district) => (
                  <div className="f-district" key={district.region.id}>
                    <h3>
                      <MapPin size={14} />
                      {t("district")} {district.region.name}
                    </h3>
                    <div className="f-region-grid">
                      {settlements
                        .filter(
                          (item) =>
                            item.region.parent_region_id === district.region.id,
                        )
                        .map((item) => {
                          const Icon =
                            specialtyIcons[item.region.specialty || ""] ||
                            Sprout;
                          const isSelected =
                            current.region.id === item.region.id;
                          return (
                            <button
                              key={item.region.id}
                              className={`f-region-card ${isSelected ? "selected" : ""}`}
                              aria-pressed={isSelected}
                              onClick={() => setSelected(item.region.code)}
                            >
                              <div>
                                <span
                                  className={`icon-tile ${item.region.specialty === "trade" ? "gold" : item.region.specialty === "industry" ? "blue" : "green"}`}
                                >
                                  <Icon size={23} />
                                </span>
                                {isSelected ? (
                                  <span className="f-card-selected">
                                    <Check size={12} />
                                    {t("selected")}
                                  </span>
                                ) : (
                                  <ArrowUpRight size={16} />
                                )}
                              </div>
                              <small>{t(item.region.region_type)}</small>
                              <h3>{item.region.name}</h3>
                              <p>{t(item.region.specialty || "")}</p>
                              <footer>
                                <span>
                                  <Users size={13} />
                                  {number(item.population.npc_total)}
                                </span>
                                <span>
                                  {t("inspect")}
                                  <ChevronRight size={13} />
                                </span>
                              </footer>
                            </button>
                          );
                        })}
                    </div>
                  </div>
                ))}
              </div>
              <aside className="panel f-region-profile">
                <div className="f-profile-head">
                  <span className="f-profile-icon">
                    <RegionIcon size={30} strokeWidth={1.5} />
                  </span>
                  <span className="eyebrow">{t("profile")}</span>
                  <h2>{current.region.name}</h2>
                  <p>
                    {t(current.region.region_type)} · {t(specialty)}
                  </p>
                </div>
                <div className="f-profile-pop">
                  <span>{t("population")}</span>
                  <strong>
                    {number(current.population.npc_total)}
                    <small> NPC</small>
                  </strong>
                </div>
                {(
                  [
                    ["infrastructure", current.state.infrastructure],
                    ["services", current.state.public_services],
                    ["trust", current.state.trust],
                    ["weather", current.state.weather],
                  ] as [string, number][]
                ).map(([key, value]) => (
                  <div className="f-indicator" key={key}>
                    <span>{t(key)}</span>
                    <strong>
                      {value}
                      <small>/100</small>
                    </strong>
                    <div
                      className={`progress ${key === "trust" ? "gold-progress" : ""}`}
                    >
                      <span style={{ width: `${value}%` }} />
                    </div>
                  </div>
                ))}
                <p className="f-baseline">
                  <Info size={14} />
                  {t("baseline")}
                </p>
              </aside>
            </div>
          </section>

          <section id="population" className="f-population">
            <div className="section-heading">
              <div>
                <span className="eyebrow">
                  {current.region.name.toUpperCase()}
                </span>
                <h2>{t("demographics")}</h2>
                <p>{t("demographicsBody")}</p>
              </div>
            </div>
            <div className="f-population-layout">
              <div className="panel f-population-panel">
                <div className="f-tabs" role="tablist" aria-label={t("people")}>
                  {(["cohorts", "resources"] as const).map((value) => (
                    <button
                      key={value}
                      role="tab"
                      id={`tab-${value}`}
                      aria-selected={tab === value}
                      aria-controls={`panel-${value}`}
                      tabIndex={tab === value ? 0 : -1}
                      onKeyDown={(event) => {
                        if (
                          event.key === "ArrowLeft" ||
                          event.key === "ArrowRight"
                        ) {
                          const next =
                            value === "cohorts" ? "resources" : "cohorts";
                          setTab(next);
                          document.getElementById(`tab-${next}`)?.focus();
                        }
                      }}
                      onClick={() => setTab(value)}
                    >
                      {value === "cohorts" ? (
                        <Users size={16} />
                      ) : (
                        <Leaf size={16} />
                      )}{" "}
                      {t(value)}
                    </button>
                  ))}
                </div>
                <div
                  role="tabpanel"
                  id={`panel-${tab}`}
                  aria-labelledby={`tab-${tab}`}
                >
                  {tab === "cohorts" ? (
                    <>
                      <div className="f-cohort-title">
                        <div>
                          <span>{t("population")}</span>
                          <strong>
                            {number(current.population.npc_total)}
                            <small> NPC</small>
                          </strong>
                        </div>
                        <span className="f-cohort-title-icon">
                          <Users size={28} />
                        </span>
                      </div>
                      <div className="f-population-bar">
                        {current.cohorts.map((cohort) => (
                          <span
                            key={cohort.group_code}
                            title={`${t(cohort.group_code)}: ${number(cohort.headcount)}`}
                            style={{
                              width: `${(cohort.headcount / current.population.npc_total) * 100}%`,
                              background: cohortColors[cohort.group_code],
                            }}
                          />
                        ))}
                      </div>
                      <div className="f-cohort-list">
                        {current.cohorts.map((cohort) => (
                          <div key={cohort.group_code}>
                            <span
                              className="f-cohort-dot"
                              style={{
                                background: cohortColors[cohort.group_code],
                              }}
                            />
                            <span>{t(cohort.group_code)}</span>
                            <strong>{number(cohort.headcount)}</strong>
                            <small>
                              {Math.round(
                                (cohort.headcount /
                                  current.population.npc_total) *
                                  100,
                              )}
                              %
                            </small>
                          </div>
                        ))}
                      </div>
                      <div className="f-workforce">
                        <div>
                          <span>{t("workingAge")}</span>
                          <strong>
                            {number(current.population.working_age_count)}
                          </strong>
                        </div>
                        <div>
                          <span>{t("employed")}</span>
                          <strong>
                            {number(current.population.employed_count)}
                          </strong>
                        </div>
                        <div>
                          <span>{t("employment")}</span>
                          <strong>
                            {(
                              current.population.employment_rate_bp / 100
                            ).toLocaleString(
                              locale === "id" ? "id-ID" : "en-US",
                              { maximumFractionDigits: 1 },
                            )}
                            %
                          </strong>
                        </div>
                      </div>
                      <p className="info-note">
                        <Info size={14} />
                        {t("cohortNote")}
                      </p>
                    </>
                  ) : (
                    <>
                      <div className="f-resource-list">
                        {current.resources.map((resource) => {
                          const Icon =
                            resource.resource_code === "WATER"
                              ? Droplets
                              : resource.resource_code === "FOREST"
                                ? Trees
                                : resource.resource_code ===
                                    "INDUSTRIAL_CAPACITY"
                                  ? Factory
                                  : Sprout;
                          return (
                            <div key={resource.resource_code}>
                              <span className="icon-tile green">
                                <Icon size={21} />
                              </span>
                              <section>
                                <strong>{t(resource.resource_code)}</strong>
                                <small>
                                  {t(resource.kind)}
                                  {resource.regeneration_per_tick > 0
                                    ? ` · +${resource.regeneration_per_tick} ${t("regeneration")}`
                                    : ""}
                                </small>
                                <div className="progress">
                                  <span
                                    style={{
                                      width: `${resource.max_quantity ? (resource.quantity / resource.max_quantity) * 100 : 0}%`,
                                    }}
                                  />
                                </div>
                              </section>
                              <span>
                                {number(resource.quantity)}
                                <small>
                                  {" "}
                                  / {number(resource.max_quantity)}
                                </small>
                              </span>
                            </div>
                          );
                        })}
                      </div>
                      <p className="info-note">
                        <Leaf size={14} />
                        {t("resourceNote")}
                      </p>
                    </>
                  )}
                </div>
              </div>
              <aside className="f-clock-panel">
                <Sun size={34} className="f-clock-sun" />
                <span className="eyebrow">{t("clock")}</span>
                <h2>
                  {t("day")} {world.last_tick_no + 1}
                </h2>
                <p>{world.status === "paused" ? t("paused") : t("nextTick")}</p>
                <strong className="f-countdown">
                  {world.status === "paused" ? "—" : countdown}
                </strong>
                <small>
                  {seconds === 0 && world.status !== "paused"
                    ? t("pendingTick")
                    : t("tickInterval")}
                </small>
                <div className="f-clock-rule" />
                <span className="f-clock-epoch">
                  {t("epoch")}
                  <strong>{date(world.epoch_at)}</strong>
                </span>
                <div className="f-water-summary">
                  <Droplets size={18} />
                  <span>
                    {t("WATER")} · {current.region.name}
                  </span>
                  <strong>
                    {water
                      ? Math.round((water.quantity / water.max_quantity) * 100)
                      : 0}
                    %
                  </strong>
                </div>
                <span className="f-clock-live">
                  <Radio size={12} />
                  {t(offline ? "offline" : "live")}
                </span>
              </aside>
            </div>
          </section>

          <section id="history" className="panel f-history">
            <div className="section-heading">
              <div>
                <h2>{t("historyTitle")}</h2>
                <p>{t("historyBody")}</p>
              </div>
              <span className="icon-tile green">
                <History size={21} />
              </span>
            </div>
            {ticks.length ? (
              <div className="f-tick-table">
                <table>
                  <thead>
                    <tr>
                      <th>{t("tick")}</th>
                      <th>{t("committedAt")}</th>
                      <th>{t("version")}</th>
                      <th>{t("stateHash")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {ticks.map((tick) => (
                      <tr key={tick.tick_no}>
                        <td>
                          <Check size={13} />
                          <strong>#{tick.tick_no}</strong>
                        </td>
                        <td>{date(tick.committed_at)}</td>
                        <td>{tick.ruleset_version}</td>
                        <td>
                          <code title={tick.state_hash}>
                            {tick.state_hash.slice(0, 16)}…
                          </code>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="f-no-ticks">
                <span>
                  <BookOpen size={28} strokeWidth={1.4} />
                </span>
                <div>
                  <h3>{t("noTicks")}</h3>
                  <p>{t("noTicksBody")}</p>
                </div>
              </div>
            )}
            <details className="f-metadata">
              <summary>
                <Fingerprint size={16} />
                {t("metadata")}
                <ChevronRight size={14} />
              </summary>
              <dl>
                <div>
                  <dt>{t("worldSeed")}</dt>
                  <dd>{world.seed}</dd>
                </div>
                <div>
                  <dt>{t("seedVersion")}</dt>
                  <dd>{world.seed_version}</dd>
                </div>
                <div>
                  <dt>{t("version")}</dt>
                  <dd>{world.ruleset_version}</dd>
                </div>
                <div>
                  <dt>{t("stateVersion")}</dt>
                  <dd>{world.state_version}</dd>
                </div>
                <div>
                  <dt>{t("scope")}</dt>
                  <dd>{t("scopeValue")}</dd>
                </div>
                <div>
                  <dt>{t("storage")}</dt>
                  <dd>PostgreSQL · relational</dd>
                </div>
                <div className="f-full-hash">
                  <dt>{t("stateHash")}</dt>
                  <dd>{overview.state_hash}</dd>
                </div>
              </dl>
            </details>
          </section>
        </main>
      </div>
      {guide && (
        <div
          className="modal-backdrop"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) setGuide(false);
          }}
        >
          <section
            className="modal f-guide"
            role="dialog"
            aria-modal="true"
            aria-labelledby="world-guide-title"
          >
            <header>
              <h2 id="world-guide-title">{t("guideTitle")}</h2>
              <button
                autoFocus
                className="icon-button"
                aria-label={t("close")}
                onClick={() => setGuide(false)}
              >
                <X size={20} />
              </button>
            </header>
            <p>{t("guideBody")}</p>
            <p>{t("guideFuture")}</p>
            <p className="info-note">
              <ShieldCheck size={16} />
              {t("seedAssumptions")}
            </p>
            <Link className="button primary full" href="/">
              {t("demo")}
              <ArrowRight size={15} />
            </Link>
          </section>
        </div>
      )}
    </div>
  );
}
