"use client";

import { useState } from "react";
import {
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  ChevronDown,
  Package,
  ShoppingBasket,
  Sprout,
  Tag,
  Wallet,
} from "lucide-react";
import Link from "./localized-link";
import type { EconView } from "../lib/economy-types";
import { marketQuote, orderOutcome } from "../lib/market-flow.mjs";
import styles from "./economy-flow.module.css";

type Props = {
  view: EconView;
  actor: string;
  region: string;
  commodity: string;
  side: "buy" | "sell";
  en: boolean;
  busy: boolean;
  ready: boolean;
  onActor: (value: string) => void;
  onRegion: (value: string) => void;
  onCommodity: (value: string) => void;
  onSide: (value: "buy" | "sell") => void;
  item: (value: string) => string;
  onOrder: (
    payload: unknown,
    success: (receipt: unknown) => string,
  ) => Promise<unknown>;
};

export function EconomyMarketplace(p: Props) {
  const { view, actor, region, commodity, side, en, busy, ready, item } = p;
  const tr = (id: string, english: string) => (en ? english : id);
  const n = (value: number) => value.toLocaleString(en ? "en-US" : "id-ID");
  const [mode, setMode] = useState<"instant" | "listing">("instant");
  const [quantity, setQuantity] = useState(1);
  const [price, setPrice] = useState(13);
  const account = view.actors?.find((a) => a.id === actor);
  const place = view.regions.find((r) => r.id === region)?.name || "—";
  const inventory = (view.inventory || []).filter(
    (row) => row.actor_id === actor && row.quantity > 0,
  );
  const available =
    inventory.find(
      (row) =>
        row.region_id === region &&
        row.commodity === commodity &&
        row.bucket === "available",
    )?.quantity || 0;
  const owned = (view.actors || []).map((a) => a.id);
  const quote = ready
    ? marketQuote(view.orders || [], owned, side, commodity)
    : null;
  const unitPrice = mode === "instant" ? quote?.price || 0 : price;
  const total = unitPrice * quantity;
  const valid =
    Number.isSafeInteger(quantity) &&
    quantity > 0 &&
    quantity <= 100000 &&
    Number.isSafeInteger(unitPrice) &&
    unitPrice > 0 &&
    unitPrice <= 1000000;
  const enough =
    side === "buy"
      ? total <= (account?.balance_minor || 0)
      : quantity <= available;
  const blocked =
    busy ||
    !ready ||
    !actor ||
    !valid ||
    !enough ||
    (mode === "instant" && !quote);
  const intent = (value: "buy" | "sell") => {
    p.onSide(value);
    setMode("instant");
    setQuantity(1);
  };
  const choose = (code: string) => {
    p.onCommodity(code);
    setQuantity(1);
  };

  function receiptMessage(receipt: unknown) {
    const result = orderOutcome(receipt);
    const parts: string[] = [];
    if (result.filled)
      parts.push(
        tr(
          `${n(result.filled)} ${item(commodity)} berhasil ${side === "buy" ? "dibeli" : "terjual"}.`,
          `${n(result.filled)} ${item(commodity)} ${side === "buy" ? "bought" : "sold"}.`,
        ),
      );
    if (result.pending)
      parts.push(
        tr(
          `${n(result.pending)} unit menunggu ${side === "buy" ? "penjual" : "pembeli"}. ${side === "buy" ? "Dana" : "Barang"} untuk jumlah ini disimpan sampai terisi atau dibatalkan.`,
          `${n(result.pending)} units await a ${side === "buy" ? "seller" : "buyer"}. ${side === "buy" ? "Funds" : "Goods"} for these units stay reserved until filled or cancelled.`,
        ),
      );
    if (result.released)
      parts.push(
        tr(
          `${n(result.released)} unit tidak terisi; ${side === "buy" ? "dana sisanya" : "barangnya"} tetap tersedia.`,
          `${n(result.released)} units did not fill; the ${side === "buy" ? "unused funds" : "goods"} remain available.`,
        ),
      );
    if (!result.filled && !result.pending)
      parts.unshift(
        tr("Belum ada transaksi yang terjadi.", "No trade was made."),
      );
    if (result.filled && side === "buy")
      parts.push(
        tr(`Barang tersimpan di ${place}.`, `Goods are stored in ${place}.`),
      );
    return parts.join(" ");
  }

  return (
    <div className={styles.marketplace}>
      <div
        className={styles.intentTabs}
        role="group"
        aria-label={tr("Tujuan transaksi", "Trade purpose")}
      >
        <button
          type="button"
          className={side === "buy" ? styles.buyActive : ""}
          aria-pressed={side === "buy"}
          onClick={() => intent("buy")}
        >
          <ShoppingBasket size={23} />
          <span>
            <strong>{tr("Beli kebutuhan", "Buy supplies")}</strong>
            <small>{tr("NUS → barang untukmu", "NUS → goods for you")}</small>
          </span>
        </button>
        <button
          type="button"
          className={side === "sell" ? styles.sellActive : ""}
          aria-pressed={side === "sell"}
          onClick={() => intent("sell")}
        >
          <Tag size={23} />
          <span>
            <strong>{tr("Jual barangmu", "Sell your goods")}</strong>
            <small>
              {tr("Hasil panen / produksi → NUS", "Harvest / production → NUS")}
            </small>
          </span>
        </button>
      </div>

      <div className={styles.context}>
        <label>
          {tr("Barang dan uang milik", "Goods and funds belong to")}
          <select
            value={actor}
            onChange={(e) => p.onActor(e.target.value)}
            disabled={!view.authenticated || busy}
          >
            {!view.authenticated && (
              <option value="">
                {tr("Masuk untuk bertransaksi", "Sign in to trade")}
              </option>
            )}
            {view.actors?.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
                {a.id === view.player_id
                  ? tr(" · Pribadi", " · Personal")
                  : tr(" · Usaha", " · Business")}
              </option>
            ))}
          </select>
        </label>
        <label>
          {tr("Lokasi barang / pasar", "Goods location / market")}
          <select value={region} onChange={(e) => p.onRegion(e.target.value)}>
            {view.regions.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div
        className={`${styles.tradeGrid} ${side === "sell" ? styles.sellLayout : ""}`}
      >
        <div
          id="trade-form"
          className={`${styles.tradePanel} ${side === "sell" ? styles.sellPanel : ""}`}
        >
          <div className={styles.stepTitle}>
            <span>1</span>
            <div>
              <h3>
                {side === "buy"
                  ? tr("Apa yang ingin kamu beli?", "What do you need?")
                  : tr("Barang apa yang mau dijual?", "What will you sell?")}
              </h3>
              <p>
                {side === "buy"
                  ? tr(
                      "Pilih gabah untuk benih, pangan, atau kebutuhan usaha.",
                      "Choose grain for seed, food, or business supplies.",
                    )
                  : tr(
                      "Gunakan stok yang tersedia pada akun dan lokasi di atas.",
                      "Use available stock in the selected account and location.",
                    )}
              </p>
            </div>
          </div>
          <div
            className={styles.goods}
            role="group"
            aria-label={tr("Pilih barang", "Choose goods")}
          >
            {view.rules.recipes.map((r) => (
              <button
                type="button"
                key={r.code}
                aria-pressed={commodity === r.code}
                className={commodity === r.code ? styles.chosen : ""}
                onClick={() => choose(r.code)}
              >
                {item(r.code)}
                {r.code === "GRAIN" && (
                  <small>{tr("Juga untuk benih", "Also used as seed")}</small>
                )}
              </button>
            ))}
          </div>
          <div className={styles.stepTitle}>
            <span>2</span>
            <div>
              <h3>{tr("Pilih cara transaksi", "Choose how to trade")}</h3>
            </div>
          </div>
          <div
            className={styles.methods}
            role="group"
            aria-label={tr("Cara transaksi", "Trade method")}
          >
            <button
              type="button"
              aria-pressed={mode === "instant"}
              onClick={() => setMode("instant")}
            >
              <strong>
                {side === "buy"
                  ? tr("Beli sekarang", "Buy now")
                  : tr("Jual sekarang", "Sell now")}
              </strong>
              <small>
                {tr("Ikuti harga yang tersedia", "Use the available price")}
              </small>
            </button>
            <button
              type="button"
              aria-pressed={mode === "listing"}
              onClick={() => setMode("listing")}
            >
              <strong>
                {side === "buy"
                  ? tr("Buat pesanan beli", "Place a buy request")
                  : tr("Pasang penawaran jual", "List for sale")}
              </strong>
              <small>
                {tr(
                  "Tentukan harga; tunggu pasangan",
                  "Set a price; wait for a match",
                )}
              </small>
            </button>
          </div>

          {!ready && (
            <p role="status" className={styles.explanation}>
              {tr(
                "Memperbarui harga dan stok lokasi ini…",
                "Updating prices and stock for this location…",
              )}
            </p>
          )}
          {ready && mode === "instant" && !quote && (
            <div className={styles.emptyQuote}>
              <strong>
                {side === "buy"
                  ? tr(
                      `Belum ada penjual ${item(commodity)}.`,
                      `No ${item(commodity)} sellers yet.`,
                    )
                  : tr(
                      `Belum ada pembeli ${item(commodity)}.`,
                      `No ${item(commodity)} buyers yet.`,
                    )}
              </strong>
              <p>
                {side === "buy"
                  ? tr(
                      "Buat pesanan pada harga pilihanmu. Dana disimpan sampai ada penjual yang cocok atau kamu membatalkannya.",
                      "Place a request at your price. Funds stay reserved until a seller matches or you cancel.",
                    )
                  : tr(
                      "Kamu tetap bisa memasang penawaran. Barang menunggu pembeli; uang baru masuk ketika terjual.",
                      "You can still list your goods. They await a buyer; you earn NUS when they sell.",
                    )}
              </p>
              <button
                type="button"
                className="button secondary"
                onClick={() => setMode("listing")}
              >
                {side === "buy"
                  ? tr("Buat pesanan beli", "Place a buy request")
                  : tr("Pasang penawaran jual", "List for sale")}
                <ArrowRight size={15} />
              </button>
            </div>
          )}
          {ready && mode === "instant" && quote && (
            <div className={styles.quote}>
              <span>
                {side === "buy"
                  ? tr("Harga penjual saat ini", "Current seller price")
                  : tr("Harga pembeli saat ini", "Current buyer price")}
              </span>
              <strong>
                {n(quote.price)} <small>NUS / {tr("unit", "unit")}</small>
              </strong>
              <small>
                {tr(
                  `${n(quote.quantity)} unit tersedia pada harga ini. Harga diperiksa kembali saat transaksi.`,
                  `${n(quote.quantity)} units at this price. Availability is checked when you submit.`,
                )}
              </small>
            </div>
          )}

          {view.authenticated ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!blocked)
                  void p.onOrder(
                    {
                      actor_id: actor,
                      region_id: region,
                      commodity,
                      side,
                      price_minor: unitPrice,
                      quantity,
                      ioc: mode === "instant",
                    },
                    receiptMessage,
                  );
              }}
            >
              <div className={styles.fields}>
                {mode === "listing" && (
                  <label>
                    {side === "buy"
                      ? tr(
                          "Harga beli maksimal per unit",
                          "Maximum buy price per unit",
                        )
                      : tr(
                          "Harga jual minimal per unit",
                          "Minimum sell price per unit",
                        )}
                    <div className="e-input-suffix">
                      <input
                        type="number"
                        min={1}
                        max={1000000}
                        step={1}
                        value={price}
                        onChange={(e) => setPrice(Number(e.target.value))}
                        required
                      />
                      <span>NUS</span>
                    </div>
                  </label>
                )}
                <label>
                  {side === "buy"
                    ? tr("Jumlah yang dibeli", "Quantity to buy")
                    : tr("Jumlah yang dijual", "Quantity to sell")}
                  <input
                    type="number"
                    min={1}
                    max={
                      side === "sell"
                        ? Math.min(100000, available) || 1
                        : 100000
                    }
                    step={1}
                    value={quantity}
                    onChange={(e) => setQuantity(Number(e.target.value))}
                    required
                  />
                </label>
              </div>
              <div className={styles.balances}>
                <span>
                  <Wallet size={15} />
                  {tr("Saldo akun", "Account balance")}
                  <strong>{n(account?.balance_minor || 0)} NUS</strong>
                </span>
                <span>
                  <Package size={15} />
                  {item(commodity)} · {place}
                  <strong>
                    {n(available)} {tr("tersedia", "available")}
                  </strong>
                </span>
              </div>
              <div className={styles.total}>
                <span>
                  {side === "buy"
                    ? tr("Batas belanja", "Spending limit")
                    : tr("Nilai jual sebelum biaya", "Sale value before fees")}
                </span>
                <strong>{valid ? n(total) : "—"} NUS</strong>
              </div>
              <p className={styles.explanation}>
                {mode === "instant"
                  ? tr(
                      "Hanya jumlah yang menemukan pasangan pada harga ini yang diproses. Sisa dana atau barang tetap tersedia.",
                      "Only units matched at this price are traded. Unused funds or goods remain available.",
                    )
                  : tr(
                      "Bagian yang cocok bisa langsung terisi. Sisanya menunggu di daftar pesanan dan penawaranmu; bisa dibatalkan.",
                      "Matching units may trade immediately. The remainder waits in your requests and listings; you can cancel it.",
                    )}
                {side === "sell" &&
                  tr(
                    ` Biaya pasar ${view.rules.market_fee_bp / 100}% dipotong saat barang terjual.`,
                    ` A ${view.rules.market_fee_bp / 100}% market fee applies when goods sell.`,
                  )}
              </p>
              {!enough && valid && (
                <p className={styles.warning}>
                  {side === "buy"
                    ? tr(
                        "Saldo akun ini belum cukup. Kurangi jumlah atau pilih akun lain.",
                        "This account has insufficient funds. Reduce the quantity or choose another account.",
                      )
                    : tr(
                        `Stok ${item(commodity)} di ${place} belum cukup. Pilih stok di panel barangmu atau panen dahulu.`,
                        `Not enough ${item(commodity)} in ${place}. Choose an item from your stock or harvest first.`,
                      )}
                </p>
              )}
              <button
                className={`button primary ${side === "sell" ? styles.sellSubmit : ""}`}
                disabled={blocked}
                aria-busy={busy}
              >
                {side === "buy" ? (
                  <ArrowDownLeft size={17} />
                ) : (
                  <ArrowUpRight size={17} />
                )}{" "}
                {busy
                  ? tr("Memproses…", "Processing…")
                  : mode === "instant"
                    ? side === "buy"
                      ? tr("Beli sekarang", "Buy now")
                      : tr("Jual sekarang", "Sell now")
                    : side === "buy"
                      ? tr("Buat pesanan beli", "Place buy request")
                      : tr("Pasang penawaran jual", "List goods for sale")}
              </button>
            </form>
          ) : (
            <div className={styles.emptyQuote}>
              <p>
                {tr(
                  "Masuk untuk membeli barang atau menjual hasil panenmu.",
                  "Sign in to buy supplies or sell your harvest.",
                )}
              </p>
              <Link href="/account" className="button primary">
                {tr("Masuk ke akun", "Sign in")}
              </Link>
            </div>
          )}
        </div>

        <aside
          className={styles.inventory}
          aria-label={tr(
            "Barang milik akun terpilih",
            "Selected account's goods",
          )}
        >
          <div className={styles.inventoryHead}>
            <Package size={23} />
            <div>
              <h3>
                {tr(
                  "Barangmu, siap untuk langkah berikutnya.",
                  "Your goods. Your next move.",
                )}
              </h3>
              <p>
                {account?.name || tr("Inventori pribadi", "Personal inventory")}
              </p>
            </div>
          </div>
          <p>
            {tr(
              "Hasil panen dan barang belian masuk ke inventori ini. Periksa lokasi sebelum menjual atau mengirim.",
              "Your harvest and purchases enter this inventory. Check their location before selling or shipping.",
            )}
          </p>
          {inventory.length ? (
            <div className={styles.stockList}>
              {inventory.map((row) => (
                <div
                  className={styles.stock}
                  key={`${row.region_id}:${row.commodity}:${row.bucket}`}
                >
                  <span>
                    <strong>{item(row.commodity)}</strong>
                    <small>
                      {view.regions.find((r) => r.id === row.region_id)?.name} ·{" "}
                      {row.bucket === "available"
                        ? tr("Tersedia", "Available")
                        : row.bucket === "reserved"
                          ? tr("Menunggu transaksi", "Reserved for trade")
                          : tr("Dalam perjalanan", "In transit")}
                    </small>
                  </span>
                  <b>{n(row.quantity)}</b>
                  {row.bucket === "available" && (
                    <a
                      href="#trade-form"
                      onClick={() => {
                        p.onRegion(row.region_id);
                        p.onCommodity(row.commodity);
                        p.onSide("sell");
                        setMode("instant");
                        setQuantity(Math.min(100000, row.quantity));
                      }}
                      aria-label={tr(
                        `Jual ${item(row.commodity)} dari ${view.regions.find((r) => r.id === row.region_id)?.name}`,
                        `Sell ${item(row.commodity)} from ${view.regions.find((r) => r.id === row.region_id)?.name}`,
                      )}
                    >
                      {tr("Jual", "Sell")}
                      <ArrowUpRight size={13} />
                    </a>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <div className={styles.noStock}>
              <Sprout size={31} />
              <strong>
                {tr(
                  "Belum ada barang pada akun ini.",
                  "This account has no goods yet.",
                )}
              </strong>
              <p>
                {tr(
                  "Mulai dengan panen di Pertanian atau beli kebutuhan di pasar ini.",
                  "Start with a harvest in Agriculture or buy supplies here.",
                )}
              </p>
              <Link href="/agriculture">
                {tr("Buka Pertanian", "Open Agriculture")}
                <ArrowRight size={15} />
              </Link>
            </div>
          )}
          <div className={styles.seedNote}>
            <Sprout size={21} />
            <span>
              <strong>
                {tr(
                  "Mau beli benih? Pilih Gabah.",
                  "Need seeds? Choose Grain.",
                )}
              </strong>
              <p>
                {tr(
                  "Satu gabah menjadi benih satu petak. Kamu juga bisa menanam kembali hasil panen.",
                  "One grain seeds one plot. You can also replant your harvest.",
                )}
              </p>
              <a
                href="#trade-form"
                onClick={() => {
                  choose("GRAIN");
                  intent("buy");
                }}
              >
                {tr("Pilih gabah untuk dibeli", "Choose grain to buy")}
                <ArrowRight size={14} />
              </a>
            </span>
          </div>
          <a href="#logistics" className={styles.shippingLink}>
            {tr(
              "Barang berada di desa lain? Kirim barang",
              "Goods in another village? Arrange a shipment",
            )}
            <ArrowRight size={15} />
          </a>
        </aside>
      </div>

      <details className={styles.book}>
        <summary>
          <span>
            {tr(
              "Lihat penjual, pembeli, dan rincian harga",
              "View sellers, buyers and price details",
            )}
          </span>
          <ChevronDown size={17} />
        </summary>
        <p>
          {tr(
            "Klik harga penjual untuk membeli, atau harga pembeli untuk menjual. Harga dan jumlah dapat berubah.",
            "Choose a seller's price to buy or a buyer's price to sell. Prices and quantities may change.",
          )}
        </p>
        <div className={styles.bookGrid}>
          {(["sell", "buy"] as const).map((bookSide) => (
            <div key={bookSide}>
              <h4>
                {bookSide === "sell"
                  ? tr("Penjual · kamu bisa membeli", "Sellers · you can buy")
                  : tr("Pembeli · kamu bisa menjual", "Buyers · you can sell")}
              </h4>
              {ready &&
                (view.orders || [])
                  .filter(
                    (order) =>
                      order.side === bookSide &&
                      order.commodity === commodity &&
                      !owned.includes(order.actor_id),
                  )
                  .slice(0, 8)
                  .map((order) => (
                    <button
                      type="button"
                      key={order.id}
                      onClick={() => {
                        p.onSide(bookSide === "sell" ? "buy" : "sell");
                        setMode("listing");
                        setPrice(order.price_minor);
                        setQuantity(1);
                      }}
                    >
                      <strong>{n(order.price_minor)} NUS</strong>
                      <span>
                        {n(order.remaining)} {tr("unit", "units")}
                      </span>
                    </button>
                  ))}
              {(!ready ||
                !(view.orders || []).some(
                  (order) =>
                    order.side === bookSide &&
                    order.commodity === commodity &&
                    !owned.includes(order.actor_id),
                )) && (
                <p>
                  {tr(
                    "Belum ada penawaran yang bisa dipilih.",
                    "No matching offers available.",
                  )}
                </p>
              )}
            </div>
          ))}
        </div>
      </details>
    </div>
  );
}
