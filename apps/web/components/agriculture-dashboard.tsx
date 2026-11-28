"use client";
import { useActionFeedback } from "../lib/use-action-feedback";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  ArrowRight,
  CheckCircle2,
  Clock3,
  Droplets,
  Leaf,
  LoaderCircle,
  RefreshCw,
  Sprout,
  Store,
  Wheat,
  Zap,
} from "lucide-react";
import { gameFetch } from "../lib/api-client";
import type { FarmView } from "../lib/farm-types";
import Link from "./localized-link";
import { useNusa } from "./nusa-provider";
import styles from "./agriculture.module.css";

export function AgricultureDashboard() {
  const nusa = useNusa();
  const english = nusa.locale === "en";
  const tr = (id: string, en: string) => (english ? en : id);
  const actor = nusa.economy?.player_id || "";
  const [view, setView] = useState<FarmView | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [notice, setNotice] = useState("");
  const feedbackRef = useActionFeedback(notice);
  const [failed, setFailed] = useState(false);
  const [pending, setPending] = useState("");
  const [seedQuantity, setSeedQuantity] = useState(3);
  const [sellQuantity, setSellQuantity] = useState(1);
  const request = useRef<AbortController | null>(null);
  const sequence = useRef(0);
  const currentActor = useRef(actor);
  currentActor.current = actor;

  const load = useCallback(
    async (fresh = false) => {
      if (
        !actor ||
        (request.current && !request.current.signal.aborted && !fresh)
      )
        return;
      request.current?.abort();
      const controller = new AbortController();
      request.current = controller;
      const generation = ++sequence.current;
      try {
        const response = await gameFetch("/v1/life/farm", {
          cache: "no-store",
          signal: controller.signal,
        });
        if (response.status === 401 || response.status === 403) {
          if (generation === sequence.current) {
            setView(null);
            setLoadError(true);
          }
          return;
        }
        if (!response.ok) throw Error("farm_unavailable");
        const next: FarmView = await response.json();
        if (
          generation === sequence.current &&
          currentActor.current === actor &&
          next.actor_id === actor
        ) {
          setView(next);
          setLoadError(false);
        }
      } catch {
        if (!controller.signal.aborted && generation === sequence.current)
          setLoadError(true);
      } finally {
        if (request.current === controller) request.current = null;
      }
    },
    [actor],
  );

  useEffect(() => {
    setView(null);
    setNotice("");
    setPending("");
    setLoadError(false);
    void load();
    const poll = setInterval(() => void load(), 10000);
    const refresh = () => void load(true);
    window.addEventListener("nusa:refresh", refresh);
    return () => {
      sequence.current++;
      request.current?.abort();
      request.current = null;
      clearInterval(poll);
      window.removeEventListener("nusa:refresh", refresh);
    };
  }, [load]);

  async function act(label: string, path: string, body: unknown) {
    setPending(label);
    setNotice("");
    setFailed(false);
    const identity = actor;
    try {
      const receipt = (await nusa.mutate(path, body, {
        refresh: "none",
      })) as Record<string, unknown>;
      if (currentActor.current !== identity) return;
      if (path === "/v1/economy/orders") {
        const filled = Number(receipt.quantity) - Number(receipt.remaining);
        if (!Number.isFinite(filled)) throw Error("unconfirmed_action");
        setFailed(filled === 0);
        setNotice(
          filled > 0
            ? tr(
                `${filled} gabah berhasil diperdagangkan.`,
                `${filled} grain traded successfully.`,
              )
            : tr(
                "Penawaran berubah sebelum transaksi. Periksa harga terbaru dan coba lagi.",
                "The offer changed before your trade. Check the latest quote and retry.",
              ),
        );
      } else {
        setNotice(
          tr("Tindakan berhasil dicatat.", "Your action has been recorded."),
        );
      }
      void load(true);
      void nusa.refresh();
    } catch (error) {
      if (currentActor.current !== identity) return;
      const code = error instanceof Error ? error.message : "";
      const messages: Record<string, string> = {
        insufficient_available_stock: tr(
          "Gabah untuk benih belum cukup di wilayah petak ini.",
          "You need more grain for seed in this plot's region.",
        ),
        insufficient_funds: tr(
          "Saldo NUS belum mencukupi.",
          "Your NUS balance is too low.",
        ),
        insufficient_energy: tr(
          "Energi belum cukup. Istirahat sejenak lalu coba lagi.",
          "Your energy is too low. Rest for a while and retry.",
        ),
        activity_unavailable: tr(
          "Periksa batas petak, kapasitas lahan, air, dan aktivitas pribadimu.",
          "Check your plot limit, available land, water and personal activity.",
        ),
        state_conflict: tr(
          "Status petak berubah. Periksa masa sewa atau tanaman yang sedang tumbuh.",
          "The plot changed. Check its lease and current crop.",
        ),
        crop_not_ready: tr(
          "Tanaman masih tumbuh. Tunggu waktu panen dari server.",
          "Your crop is still growing. Wait until the server's harvest time.",
        ),
        unconfirmed_action: tr(
          "Periksa tindakan yang belum terkonfirmasi pada pemberitahuan aplikasi.",
          "Check your unconfirmed action in the application notice.",
        ),
      };
      setFailed(true);
      setNotice(
        messages[code] ||
          tr(
            "Hasil belum terkonfirmasi. Periksa koneksi dan status tindakanmu.",
            "The result is unconfirmed. Check your connection and action status.",
          ),
      );
      void load(true);
    } finally {
      if (currentActor.current === identity) setPending("");
    }
  }

  const profile = nusa.life?.profile[0];
  const farm = view?.actor_id === actor ? view : null;
  const busy = nusa.working || !!pending || nusa.state !== "ready";
  const now = nusa.now || Date.parse(farm?.server_time || "") || Date.now();
  const format = (value: number) =>
    value.toLocaleString(english ? "en-US" : "id-ID");
  const date = (value: string) =>
    new Date(value).toLocaleString(english ? "en-GB" : "id-ID", {
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
    });

  if (!profile || !actor)
    return (
      <div className={styles.page}>
        <div className="eyebrow">
          {tr("LAHAN & PERTANIAN", "LAND & AGRICULTURE")}
        </div>
        <h1>{tr("Tumbuhkan ceritamu di Nusa.", "Grow your story in Nusa.")}</h1>
        <p>
          {tr(
            "Masuk dan buat karakter untuk mengelola petak di desa domisilimu.",
            "Sign in and create a character to manage plots in your home region.",
          )}
        </p>
        <Link className="button primary" href="/account">
          {tr("Buka akun", "Open account")}
          <ArrowRight size={16} />
        </Link>
      </div>
    );

  if (!farm)
    return (
      <div className={styles.page}>
        <h1>{tr("Lahan & Pertanian", "Land & Agriculture")}</h1>
        <p role="status">
          {loadError
            ? tr("Lahan belum dapat dimuat.", "Your farm could not be loaded.")
            : tr("Memuat lahanmu…", "Loading your farm…")}
        </p>
        {loadError && (
          <button className="button secondary" onClick={() => void load(true)}>
            {tr("Coba lagi", "Retry")}
          </button>
        )}
      </div>
    );

  const home = farm.home[0];
  const rules = farm.rules;
  const held = farm.plots.filter(
    (plot) =>
      Date.parse(plot.lease_ends_at) > now || plot.crop_status !== "empty",
  ).length;
  const ask = farm.quotes.find((quote) => quote.side === "sell");
  const bid = farm.quotes.find((quote) => quote.side === "buy");
  const personalBusy = nusa.life?.busy === true;
  function trade(event: FormEvent, side: "buy" | "sell") {
    event.preventDefault();
    const quote = side === "buy" ? ask : bid;
    if (!quote) return;
    const quantity = side === "buy" ? seedQuantity : sellQuantity;
    void act(side, "/v1/economy/orders", {
      actor_id: actor,
      region_id: farm!.home_region_id,
      commodity: "GRAIN",
      side,
      price_minor: quote.price_minor,
      quantity,
      ioc: true,
    });
  }

  return (
    <div className={styles.page}>
      <header className={styles.hero}>
        <div>
          <div className="eyebrow">
            {home.region_name} ·{" "}
            {tr("DARI BENIH MENJADI HASIL", "FROM SEED TO HARVEST")}
          </div>
          <h1>
            {tr(
              "Rawat lahan. Tumbuhkan kehidupan.",
              "Tend the land. Grow a living.",
            )}
          </h1>
          <p>
            {tr(
              "Tanam gabah dari inventory, biarkan tumbuh, lalu panen untuk dijual atau ditanam kembali.",
              "Plant grain from your inventory, let it grow, then harvest to sell or sow again.",
            )}
          </p>
          <div className={styles.flow}>
            <span>
              <Sprout size={15} />
              {tr("Tanam", "Plant")}
            </span>
            <ArrowRight size={14} />
            <span>
              <Clock3 size={15} />
              {rules.growth_seconds / 60} {tr("menit", "minutes")}
            </span>
            <ArrowRight size={14} />
            <span>
              <Wheat size={15} />
              {tr("Panen & jual", "Harvest & sell")}
            </span>
          </div>
        </div>
        <div className={styles.heroArt} aria-hidden="true">
          <Wheat size={116} strokeWidth={1} />
          <Sprout size={54} strokeWidth={1} />
        </div>
      </header>

      {notice && (
        <div
          ref={feedbackRef}
          tabIndex={-1}
          data-action-feedback
          aria-atomic="true"
          className={`${styles.notice} ${failed ? styles.error : ""}`}
          role={failed ? "alert" : "status"}
        >
          <CheckCircle2 size={18} />
          {notice}
        </div>
      )}
      {loadError && (
        <div className={styles.error} role="status">
          {tr(
            "Pembaruan tertunda. Tampilan ini memakai catatan terakhir yang diterima.",
            "Updates are delayed. This view shows the last confirmed records.",
          )}{" "}
          <button className="button ghost" onClick={() => void load(true)}>
            <RefreshCw size={14} />
            {tr("Perbarui", "Refresh")}
          </button>
        </div>
      )}

      <div className={styles.stats}>
        <div>
          <span>{tr("Hak kelola aktif", "Held plots")}</span>
          <strong>
            {held}
            <small> / {rules.max_plots}</small>
          </strong>
        </div>
        <div>
          <span>{tr("Gabah di domisili", "Grain at home")}</span>
          <strong>
            {format(home.grain_available)}
            <small> GRAIN</small>
          </strong>
        </div>
        <div>
          <span>{tr("Dompet pribadi", "Personal wallet")}</span>
          <strong>
            {format(profile.wallet_minor)}
            <small> NUS</small>
          </strong>
        </div>
        <div>
          <span>
            <Zap size={14} />
            {tr("Energi", "Energy")}
          </span>
          <strong>
            {profile.energy}
            <small> / 100</small>
          </strong>
        </div>
      </div>

      <section className={styles.panel} id="plots">
        <div className={styles.sectionHead}>
          <div>
            <h2>
              <Leaf size={20} />
              {tr("Petak milik kelolamu", "Your managed plots")}
            </h2>
            <p>
              {tr(
                "Hak kelola tujuh hari. Tanaman terus tumbuh ketika kamu keluar.",
                "Seven-day management rights. Crops keep growing while you are away.",
              )}
            </p>
          </div>
          <button
            className="button primary"
            disabled={
              busy ||
              held >= rules.max_plots ||
              farm.available_plots < 1 ||
              profile.wallet_minor < rules.lease_minor
            }
            aria-busy={pending === "lease"}
            onClick={() => void act("lease", "/v1/life/farm/leases", {})}
          >
            {pending === "lease" ? (
              <LoaderCircle size={16} className={styles.spin} />
            ) : (
              <Sprout size={16} />
            )}
            {tr("Sewa petak", "Lease a plot")} · {rules.lease_minor} NUS
          </button>
        </div>
        <small>
          {farm.available_plots}{" "}
          {tr(
            "unit kapasitas lahan tersedia di wilayah ini.",
            "units of farm capacity available in this region.",
          )}
        </small>
        {farm.plots.length === 0 ? (
          <div className={styles.empty}>
            <Sprout size={40} strokeWidth={1} />
            <h3>{tr("Mulai dari satu petak.", "Start with one plot.")}</h3>
            <p>
              {tr(
                "Sewa petak, beli gabah untuk benih, lalu mulai menanam.",
                "Lease a plot, buy grain for seed, then start planting.",
              )}
            </p>
          </div>
        ) : (
          <div className={styles.plots}>
            {farm.plots.map((plot) => {
              const ready = !!plot.ready_at && Date.parse(plot.ready_at) <= now;
              const growing = !!plot.cycle_id;
              const expired = Date.parse(plot.lease_ends_at) <= now;
              const atHome = plot.region_id === farm.home_region_id;
              const canPlant =
                atHome &&
                !growing &&
                Date.parse(plot.lease_ends_at) >=
                  now + rules.growth_seconds * 1000 &&
                plot.grain_available >= rules.seed_quantity;
              const remaining =
                Math.max(
                  0,
                  Math.ceil((Date.parse(plot.ready_at || "") - now) / 1000),
                ) || 0;
              const progress =
                plot.planted_at && plot.ready_at
                  ? Math.max(
                      0,
                      Math.min(
                        100,
                        ((now - Date.parse(plot.planted_at)) /
                          (Date.parse(plot.ready_at) -
                            Date.parse(plot.planted_at))) *
                          100,
                      ),
                    )
                  : 0;
              return (
                <article
                  key={plot.id}
                  className={`${styles.plot} ${ready ? styles.ready : ""}`}
                >
                  <div className={styles.plotHead}>
                    <span>
                      {tr("Petak", "Plot")} {plot.plot_no}
                    </span>
                    <span className={styles.badge}>
                      {growing
                        ? ready
                          ? tr("Siap panen", "Ready")
                          : tr("Tumbuh", "Growing")
                        : expired
                          ? tr("Sewa berakhir", "Lease ended")
                          : tr("Siap ditanami", "Empty")}
                    </span>
                  </div>
                  <div className={styles.cropArt} aria-hidden="true">
                    {growing ? (
                      <Wheat size={66} strokeWidth={1.2} />
                    ) : (
                      <Sprout size={54} strokeWidth={1.2} />
                    )}
                  </div>
                  <h3>
                    {growing
                      ? tr("Gabah", "Grain")
                      : tr("Ruang untuk tumbuh", "Room to grow")}
                  </h3>
                  <small>
                    {plot.region_name} · {tr("Sewa hingga", "Lease until")}{" "}
                    {date(plot.lease_ends_at)}
                  </small>
                  {growing ? (
                    <>
                      <div
                        className={styles.progress}
                        role="progressbar"
                        aria-label={tr("Pertumbuhan tanaman", "Crop growth")}
                        aria-valuenow={Math.floor(progress)}
                        aria-valuemin={0}
                        aria-valuemax={100}
                      >
                        <i style={{ width: `${progress}%` }} />
                      </div>
                      <p>
                        {ready
                          ? tr(
                              `${plot.output_quantity} gabah siap dipanen`,
                              `${plot.output_quantity} grain ready to harvest`,
                            )
                          : `${Math.floor(remaining / 60)}:${String(remaining % 60).padStart(2, "0")} · ${tr("menuju panen", "until harvest")}`}
                        {!ready &&
                          tr(
                            ` · Perkiraan hasil: ${plot.output_quantity} gabah`,
                            ` · Expected yield: ${plot.output_quantity} grain`,
                          )}
                      </p>
                      <button
                        className="button primary"
                        disabled={
                          busy ||
                          personalBusy ||
                          !ready ||
                          profile.energy < rules.harvest_energy
                        }
                        aria-busy={pending === plot.id}
                        onClick={() =>
                          void act(plot.id, "/v1/life/farm/harvest", {
                            cycle_id: plot.cycle_id,
                          })
                        }
                      >
                        {pending === plot.id ? (
                          <LoaderCircle size={16} className={styles.spin} />
                        ) : (
                          <Wheat size={16} />
                        )}
                        {tr("Panen", "Harvest")} · {rules.harvest_energy}{" "}
                        <Zap size={13} />
                      </button>
                    </>
                  ) : (
                    <>
                      <p>
                        {rules.seed_quantity} {tr("gabah benih", "grain seed")}{" "}
                        · {rules.water} {tr("air", "water")} ·{" "}
                        {rules.plant_energy} {tr("energi", "energy")}
                      </p>
                      <button
                        className="button secondary"
                        disabled={
                          busy ||
                          personalBusy ||
                          !canPlant ||
                          profile.energy < rules.plant_energy ||
                          home.water_available < rules.water
                        }
                        aria-busy={pending === plot.id}
                        onClick={() =>
                          void act(plot.id, "/v1/life/farm/plant", {
                            plot_id: plot.id,
                          })
                        }
                      >
                        {pending === plot.id ? (
                          <LoaderCircle size={16} className={styles.spin} />
                        ) : (
                          <Sprout size={16} />
                        )}
                        {tr("Tanam gabah", "Plant grain")}
                      </button>
                      {!canPlant && (
                        <small>
                          {!atHome
                            ? tr(
                                "Penanaman mengikuti desa domisili.",
                                "Planting follows your home region.",
                              )
                            : expired ||
                                Date.parse(plot.lease_ends_at) <
                                  now + rules.growth_seconds * 1000
                              ? tr(
                                  "Perpanjang sewa sebelum menanam.",
                                  "Renew your lease before planting.",
                                )
                              : tr(
                                  "Beli atau simpan satu gabah untuk benih.",
                                  "Buy or keep one grain for seed.",
                                )}
                        </small>
                      )}
                    </>
                  )}
                  {atHome &&
                    Date.parse(plot.lease_ends_at) <=
                      now + rules.renew_window_seconds * 1000 && (
                      <button
                        className="button ghost"
                        disabled={
                          busy || profile.wallet_minor < rules.lease_minor
                        }
                        onClick={() =>
                          void act(`renew-${plot.id}`, "/v1/life/farm/leases", {
                            plot_id: plot.id,
                          })
                        }
                      >
                        {tr("Perpanjang 7 hari", "Renew for 7 days")} ·{" "}
                        {rules.lease_minor} NUS
                      </button>
                    )}
                </article>
              );
            })}
          </div>
        )}
      </section>

      <section className={styles.market} id="farm-market">
        <div className={styles.panel}>
          <h2>
            <Store size={20} />
            {tr("Gabah untuk benih", "Grain for seed")}
          </h2>
          <p>
            {tr(
              "Satu gabah dari inventory dipakai untuk menanam satu petak. Gabah hasil panen juga bisa ditanam kembali.",
              "One grain from your inventory plants one plot. Harvested grain can also be replanted.",
            )}
          </p>
          <form onSubmit={(event) => trade(event, "buy")}>
            <label htmlFor="farm-seed-quantity">
              {tr("Jumlah gabah", "Grain quantity")}
            </label>
            <input
              id="farm-seed-quantity"
              type="number"
              min={1}
              max={Math.min(30, ask?.quantity || 30)}
              value={seedQuantity}
              onChange={(event) => setSeedQuantity(Number(event.target.value))}
              required
            />
            <small>
              {ask
                ? tr(
                    `Harga penawaran ${ask.price_minor} NUS/unit · maksimal ${ask.price_minor * seedQuantity} NUS`,
                    `Ask ${ask.price_minor} NUS/unit · maximum ${ask.price_minor * seedQuantity} NUS`,
                  )
                : tr(
                    "Penawaran jual belum tersedia. Cek pasar wilayah.",
                    "No sell offer is available. Check the regional market.",
                  )}
            </small>
            <button
              className="button secondary"
              disabled={
                busy ||
                !ask ||
                seedQuantity < 1 ||
                !Number.isInteger(seedQuantity) ||
                profile.wallet_minor < (ask?.price_minor || 0) * seedQuantity
              }
            >
              {pending === "buy" ? (
                <LoaderCircle size={16} className={styles.spin} />
              ) : (
                <Sprout size={16} />
              )}
              {tr("Beli gabah", "Buy grain")}
            </button>
          </form>
        </div>
        <div className={styles.panel}>
          <h2>
            <Wheat size={20} />
            {tr("Hasil panen ke pasar", "Harvest to market")}
          </h2>
          <p>
            {tr(
              "Jual gabah dari domisili kepada penawaran beli yang tersedia. Harga dan ketersediaan mengikuti pasar bersama.",
              "Sell grain at home to available buy offers. Prices and availability follow the shared market.",
            )}
          </p>
          <form onSubmit={(event) => trade(event, "sell")}>
            <label htmlFor="farm-sell-quantity">
              {tr("Jumlah yang dijual", "Quantity to sell")}
            </label>
            <input
              id="farm-sell-quantity"
              type="number"
              min={1}
              max={
                Math.min(
                  home.grain_available,
                  bid?.quantity || home.grain_available,
                ) || 1
              }
              value={sellQuantity}
              onChange={(event) => setSellQuantity(Number(event.target.value))}
              required
            />
            <small>
              {bid
                ? tr(
                    `Penawaran beli ${bid.price_minor} NUS/unit · biaya pasar ${nusa.economy?.rules.market_fee_bp || 0}/10.000 dari nilai transaksi`,
                    `Bid ${bid.price_minor} NUS/unit · market fee ${nusa.economy?.rules.market_fee_bp || 0}/10,000 of trade value`,
                  )
                : tr(
                    "Penawaran beli belum tersedia. Kamu bisa memasang harga di pasar.",
                    "No buy offer is available. You can list your own price in the market.",
                  )}
            </small>
            <button
              className="button primary"
              disabled={
                busy ||
                !bid ||
                sellQuantity < 1 ||
                !Number.isInteger(sellQuantity) ||
                home.grain_available < sellQuantity
              }
            >
              {pending === "sell" ? (
                <LoaderCircle size={16} className={styles.spin} />
              ) : (
                <Store size={16} />
              )}
              {tr("Jual gabah", "Sell grain")}
            </button>
          </form>
          <Link
            href="/economy#market"
            className={styles.link}
            onClick={() => nusa.setRegion(farm.home_region_id)}
          >
            {tr("Buka pasar & inventory", "Open market & inventory")}
            <ArrowRight size={15} />
          </Link>
        </div>
      </section>

      <section className={styles.panel} id="farm-history">
        <h2>
          <Clock3 size={20} />
          {tr("Riwayat kebunmu", "Your farm history")}
        </h2>
        {farm.history.length === 0 ? (
          <p>
            {tr(
              "Siklus pertamamu akan tercatat di sini.",
              "Your first crop cycle will appear here.",
            )}
          </p>
        ) : (
          <div className={styles.history}>
            {farm.history.slice(0, 8).map((cycle) => (
              <div key={cycle.id}>
                <Wheat size={18} />
                <span>
                  <strong>
                    {tr("Petak", "Plot")} {cycle.plot_no} · {cycle.region_name}
                  </strong>
                  <small>
                    {date(cycle.planted_at)} →{" "}
                    {date(cycle.harvested_at || cycle.ready_at)}
                  </small>
                </span>
                <b>
                  {cycle.status === "harvested"
                    ? `+${cycle.output_quantity} GRAIN · +${rules.harvest_xp} XP`
                    : tr("Tumbuh / siap panen", "Growing / ready")}
                </b>
              </div>
            ))}
          </div>
        )}
        <div className={styles.note}>
          <Droplets size={17} />
          <p>
            {tr(
              "Tanam dan panen memakai energi saat dilakukan. Pertumbuhan berjalan sendiri. Hasil yang siap tetap dapat dipanen setelah sewa berakhir; perpanjang sewa untuk menanam lagi.",
              "Planting and harvesting use energy when performed. Growth is passive. Ready crops can still be harvested after a lease ends; renew to plant again.",
            )}
          </p>
        </div>
      </section>
    </div>
  );
}
