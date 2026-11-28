"use client";
import { useActionFeedback } from "../lib/use-action-feedback";
import { gameFetch } from "../lib/api-client";
import Link from "./localized-link";
import { usePageAnchor } from "../lib/use-page-anchor";
import { useState, type FormEvent } from "react";
import {
  ArrowRight,
  BookOpen,
  CheckCircle2,
  Clock3,
  HandHeart,
  Landmark,
  Leaf,
  Package,
  Sprout,
  Store,
  TrendingUp,
  Users,
  Wallet,
  Wheat,
  Zap,
} from "lucide-react";
import { useNusa, notifyWorldChange } from "./nusa-provider";
const items: Record<string, [string, string]> = {
  GRAIN: ["Gabah", "Grain"],
  VEGETABLE: ["Sayuran", "Vegetables"],
  LUMBER: ["Kayu", "Lumber"],
  FOOD: ["Pangan olahan", "Food"],
  TOOLS: ["Peralatan", "Tools"],
};
export function LifeDashboard({ character = false }: { character?: boolean }) {
  const n = useNusa(),
    en = n.locale === "en",
    tr = (a: string, b: string) => (en ? b : a),
    p = n.life?.profile[0],
    l = n.life,
    e = n.economy;
  const [name, setName] = useState(""),
    [home, setHome] = useState(""),
    [skill, setSkill] = useState("agriculture"),
    [employer, setEmployer] = useState(""),
    [notice, setNotice] = useState(""),
    [failed, setFailed] = useState(false),
    [joining, setJoining] = useState(false);
  usePageAnchor(n.life);
  const feedbackRef = useActionFeedback(notice);
  const fmt = (x: number) => x.toLocaleString(en ? "en-US" : "id-ID"),
    label = (x: string) => items[x]?.[en ? 1 : 0] || x,
    skillName = (s: string) =>
      ({
        agriculture: tr("Pertanian", "Agriculture"),
        trade: tr("Perdagangan", "Trade"),
        civic: tr("Kemasyarakatan", "Community"),
      })[s] || s;
  const errors: Record<string, string> = {
    insufficient_capacity_or_labor: tr(
      "Kesempatan kerja atau kapasitas belum tersedia. Selesaikan aktivitas yang berjalan atau pilih tempat kerja lain.",
      "Work or capacity is unavailable. Finish your current activity or choose another employer.",
    ),
    insufficient_energy: tr(
      "Energi belum cukup. Energi pulih lima poin setiap menit di luar kontrak kerja.",
      "Not enough energy. Five points recover each minute outside work contracts.",
    ),
    activity_unavailable: tr(
      "Selesaikan aktivitas yang sedang berjalan, atau periksa batas panen harian.",
      "Finish your current activity or check the daily harvest limit.",
    ),
    insufficient_funds: tr(
      "Saldo dompet belum cukup untuk kegiatan ini.",
      "Your wallet has insufficient funds for this activity.",
    ),
    unconfirmed_action: tr(
      "Periksa hasil tindakan sebelumnya melalui pemberitahuan di atas.",
      "Check your previous action using the notice above.",
    ),
    connection_unavailable: tr(
      "Koneksi belum siap. Coba lagi setelah terhubung.",
      "The connection is not ready. Retry when connected.",
    ),
    state_conflict: tr(
      "Catatan ini sudah terhubung atau statusnya berubah.",
      "This record is already linked or its state changed.",
    ),
  };
  async function action(path: string, body: unknown = {}) {
    setNotice("");
    setFailed(false);
    try {
      await n.mutate(path, body);
      setNotice(
        tr(
          "Tindakanmu tercatat. Progres akan berlanjut di seluruh Nusa.",
          "Your action is recorded. Your progress continues throughout Nusa.",
        ),
      );
    } catch (err) {
      setFailed(true);
      setNotice(
        errors[err instanceof Error ? err.message : ""] ||
          tr(
            "Hasil belum terkonfirmasi. Periksa kembali saat koneksi pulih.",
            "The result is unconfirmed. Check again when connected.",
          ),
      );
    }
  }
  async function join(event: FormEvent) {
    event.preventDefault();
    if (joining) return;
    setJoining(true);
    setNotice("");
    try {
      let key = sessionStorage.getItem("nusa-onboard-key");
      const body = {
        name: name.trim(),
        region_id: home || n.region || e?.regions[0]?.id,
      };
      const signature = JSON.stringify(body);
      const saved = sessionStorage.getItem("nusa-onboard-request");
      if (saved && saved !== signature) throw Error("unconfirmed_action");
      if (!key) {
        key = Array.from(crypto.getRandomValues(new Uint8Array(32)), (b) =>
          b.toString(16).padStart(2, "0"),
        ).join("");
        sessionStorage.setItem("nusa-onboard-key", key);
      }
      sessionStorage.setItem("nusa-onboard-request", signature);
      const r = await gameFetch("/v1/economy/session", {
        method: "POST",
        headers: { "Content-Type": "application/json", "Idempotency-Key": key },
        body: signature,
      });
      const v = await r.json();
      if (!r.ok) {
        if (r.status < 500) {
          sessionStorage.removeItem("nusa-onboard-key");
          sessionStorage.removeItem("nusa-onboard-request");
        }
        throw Error(v.error);
      }
      sessionStorage.removeItem("nusa-onboard-key");
      sessionStorage.removeItem("nusa-onboard-request");
      n.setRegion(body.region_id || "");
      await n.refresh();
      notifyWorldChange();
      setFailed(false);
      setNotice(
        tr(
          "Selamat datang. Ceritamu di Nusa dimulai.",
          "Welcome. Your Nusa story begins.",
        ),
      );
    } catch (err) {
      setFailed(true);
      setNotice(
        errors[err instanceof Error ? err.message : ""] ||
          tr(
            "Pendaftaran belum terkonfirmasi. Coba lagi dengan nama dan wilayah yang sama.",
            "Registration is unconfirmed. Retry with the same name and region.",
          ),
      );
    } finally {
      setJoining(false);
    }
  }
  const date = (at: string) =>
      new Date(at).toLocaleString(en ? "en-GB" : "id-ID", {
        day: "2-digit",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      }),
    remaining = (at: string) => {
      const seconds = Math.max(0, Math.ceil((Date.parse(at) - n.now) / 1000));
      return seconds
        ? `${Math.floor(seconds / 60)}m ${seconds % 60}s`
        : tr("Menunggu verifikasi", "Awaiting verification");
    };
  const disabled = n.working || n.state !== "ready",
    busy = disabled || !!l?.busy;
  const employers =
      e?.businesses.filter(
        (b) => b.npc && b.status === "active" && b.region_id === p?.region_id,
      ) || [],
    target = employers.some((b) => b.id === employer)
      ? employer
      : employers[0]?.id || "";
  const nextWorkAt = Math.max(
    0,
    ...(l?.work.map(
      (w) =>
        Date.parse(w.finish_at) -
        (e?.rules.work_seconds ?? 300) * 1000 +
        (e?.rules.work_cooldown_seconds ?? 0) * 1000,
    ) || []),
  );
  const workCoolingDown = n.now < nextWorkAt;
  const active = [
    ...(l?.jobs
      .filter((j) => j.status === "running")
      .map((j) => ({
        id: j.id,
        title:
          j.kind === "harvest"
            ? tr("Merawat & memanen lahan", "Tending & harvesting")
            : tr("Belajar ", "Studying ") + skillName(j.skill),
        at: j.finish_at,
        href: "/character#skills",
      })) || []),
    ...(l?.work
      .filter((j) => j.status === "running")
      .map((j) => ({
        id: j.id,
        title: j.employer,
        at: j.finish_at,
        href: "/economy#business",
      })) || []),
    ...(l?.volunteering
      .filter((j) => j.status === "running" && j.finish_at)
      .map((j) => ({
        id: j.id,
        title: j.title,
        at: j.finish_at!,
        href: "/community?tab=events",
      })) || []),
    ...(l?.public_work
      .filter((j) => j.status === "running")
      .map((j) => ({
        id: j.id,
        title: tr("Padat karya publik", "Public employment"),
        at: j.finish_at,
        href: "/governance#finance",
      })) || []),
  ];
  return (
    <main className="page-content f-content u-home">
      <div className="page-heading">
        <div>
          <span className="eyebrow">
            {tr(
              character
                ? "IDENTITAS · KEAHLIAN · KONTRIBUSI"
                : "KEHIDUPAN SEHARI-HARI DI NUSA",
              character
                ? "IDENTITY · SKILLS · CONTRIBUTIONS"
                : "YOUR EVERYDAY LIFE IN NUSA",
            )}
          </span>
          <h1>
            {tr(
              character
                ? "Karakter dan perjalananmu."
                : "Satu hari. Banyak cerita.",
              character
                ? "Your character and your journey."
                : "One day. Many stories.",
            )}
          </h1>
          <p>
            {tr(
              "Dari aktivitas kecil, tumbuh usaha, kepercayaan, dan kehidupan bersama.",
              "Small everyday actions grow into businesses, trust and a shared community.",
            )}
          </p>
        </div>
        <Link className="u-text-link" href={character ? "/" : "/character"}>
          {tr(
            character ? "Kembali beraktivitas" : "Lihat karakter",
            character ? "Back to your day" : "View character",
          )}
          <ArrowRight size={15} />
        </Link>
      </div>
      {notice && (
        <div
          ref={feedbackRef}
          tabIndex={-1}
          data-action-feedback
          aria-atomic="true"
          className={`e-notice ${failed ? "error" : ""}`}
          role={failed ? "alert" : "status"}
        >
          {notice}
        </div>
      )}
      {!p ? (
        <section className="u-welcome" id="start">
          <div>
            <span className="eyebrow">
              {tr("TEMUKAN TEMPATMU", "FIND YOUR PLACE")}
            </span>
            <h2>
              {tr(
                "Cerita besar dimulai dari langkah pertamamu.",
                "A great story starts with your first step.",
              )}
            </h2>
            <p>
              {tr(
                "Pilih rumah, kenali tetangga, dan mulai berkontribusi. Karakter yang sama menemanimu saat bekerja, berdagang, bergabung dalam komunitas, dan bermusyawarah.",
                "Choose a home, meet your neighbors and begin contributing. The same character follows you through work, trade, community and public life.",
              )}
            </p>
            <div className="u-welcome-icons">
              <Sprout />
              <Store />
              <Users />
              <Landmark />
            </div>
            <Link href="/world">
              {tr("Kenali dunia Nusa dahulu", "Explore Nusa first")}
              <ArrowRight size={16} />
            </Link>
            <Link href="/guide">
              {tr("Baru bermain? Baca panduan pemain", "New here? Read the player guide")}
              <ArrowRight size={16} />
            </Link>
          </div>
          <div className="u-welcome-form">
            {n.state === "loading" ? (
              <p>
                {tr("Menghubungkan perjalananmu…", "Connecting your journey…")}
              </p>
            ) : e?.local_onboarding ? (
              <form onSubmit={join}>
                <h3>{tr("Mulai ceritamu", "Start your story")}</h3>
                <label>
                  {tr("Nama karakter", "Character name")}
                  <input
                    required
                    minLength={2}
                    maxLength={50}
                    value={name}
                    onChange={(v) => setName(v.target.value)}
                    placeholder={tr("Nama karaktermu", "Your character name")}
                  />
                </label>
                <label>
                  {tr(
                    "Desa / kelurahan tempat tinggal",
                    "Home village / neighborhood",
                  )}
                  <select
                    value={home || n.region || e.regions[0]?.id || ""}
                    onChange={(v) => setHome(v.target.value)}
                  >
                    {e.regions.map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name}
                      </option>
                    ))}
                  </select>
                </label>
                <p>
                  {tr("Modal awal", "Starting funds")}{" "}
                  {fmt(e.rules.starter_minor)} NUS ·{" "}
                  {tr(
                    "Identitas pengujian lokal, progres tersimpan.",
                    "Local test identity, saved progress.",
                  )}
                </p>
                <button
                  className="button primary"
                  disabled={joining || n.state === "offline"}
                >
                  {tr("Masuk ke Nusa", "Enter Nusa")}
                  <ArrowRight size={16} />
                </button>
              </form>
            ) : (
              <p><Link className="button primary" href="/account">{tr("Masuk atau buat akun", "Sign in or create an account")}</Link></p>
            )}
          </div>
        </section>
      ) : (
        <>
          <section className="u-personal-hero">
            <div>
              <span className="eyebrow">
                {p.rt_name} · {p.rw_name} · {p.region_name}
              </span>
              <h2>
                {tr("Selamat datang kembali, ", "Welcome back, ")}
                {p.name}.
              </h2>
              <p>
                {active.length
                  ? tr(
                      "Aktivitasmu terus berjalan. Sambil menunggu, ikuti kabar lingkungan atau rencanakan langkah berikutnya.",
                      "Your activity is underway. Catch up with your community or plan your next step while it continues.",
                    )
                  : tr(
                      "Tanah untuk dirawat. Gagasan untuk dibagikan. Tetangga untuk diajak bekerja sama.",
                      "Land to tend. Ideas to share. Neighbors to work with.",
                    )}
              </p>
              <Link
                className="button cream"
                href={
                  character ? "/#activities" : "/community?tab=neighborhood"
                }
              >
                {tr(
                  character ? "Mulai aktivitas hari ini" : "Sapa lingkunganmu",
                  character
                    ? "Begin today's activity"
                    : "Visit your neighborhood",
                )}
                <ArrowRight size={16} />
              </Link>
            </div>
            <div className="u-hero-progress">
              <div className="u-large-avatar">{p.name.slice(0, 1)}</div>
              <strong>
                {tr("Level", "Level")} {p.level}
              </strong>
              <div className="u-progress">
                <i style={{ width: `${p.xp % 100}%` }} />
              </div>
              <small>
                {fmt(p.xp % 100)} / 100 XP{" "}
                {tr("menuju level berikutnya", "toward your next level")}
              </small>
              <span>
                {l?.offices.map((o) => o.code).join(" · ") ||
                  tr("Warga Nusa", "Nusa citizen")}
              </span>
            </div>
          </section>
          <div className="u-stat-grid">
            <section>
              <Wallet />
              <span>{tr("Dompet yang sama", "Your shared wallet")}</span>
              <strong>
                {fmt(p.wallet_minor)} <small>NUS</small>
              </strong>
              <Link href="/economy#ledger">
                {tr("Lihat catatan keuangan", "Financial records")} →
              </Link>
            </section>
            <section>
              <Zap />
              <span>{tr("Energi aktivitas", "Activity energy")}</span>
              <strong>
                {p.energy}
                <small> / 100</small>
              </strong>
              <div className="u-progress">
                <i style={{ width: `${p.energy}%` }} />
              </div>
              <small>
                {tr(
                  "Pulih 5 poin / menit di luar kontrak kerja",
                  "Recovers 5 points / minute outside work contracts",
                )}
              </small>
            </section>
            <section>
              <TrendingUp />
              <span>{tr("Pengalaman karakter", "Character experience")}</span>
              <strong>
                {fmt(p.xp)} <small>XP</small>
              </strong>
              <small>
                {tr("Dari kegiatan yang selesai", "From completed activities")}
              </small>
            </section>
            <section>
              <Users />
              <span>{tr("Organisasi yang diikuti", "Your organizations")}</span>
              <strong>{l?.organizations.length || 0}</strong>
              <Link href="/community?tab=organizations">
                {tr("Bangun tujuan bersama", "Build a shared purpose")} →
              </Link>
            </section>
          </div>
          {active.length > 0 && (
            <section
              className="u-running"
              aria-label={tr("Aktivitas berlangsung", "Activities in progress")}
            >
              {active.map((j) => (
                <div key={j.id}>
                  <Clock3 size={21} />
                  <span>
                    <strong>{j.title}</strong>
                    <small>
                      {tr(
                        "Tetap berjalan ketika kamu berpindah halaman.",
                        "Continues when you visit another page.",
                      )}
                    </small>
                  </span>
                  <b>{remaining(j.at)}</b>
                  <Link
                    href={j.href}
                    aria-label={
                      tr("Lihat aktivitas ", "View activity ") + j.title
                    }
                  >
                    <ArrowRight size={18} />
                  </Link>
                </div>
              ))}
            </section>
          )}
          {!character && (
            <section id="activities" className="u-section">
              <div className="u-section-heading">
                <div>
                  <span className="eyebrow">
                    {tr(
                      "LANGKAH KECIL, DAMPAK NYATA",
                      "SMALL ACTIONS, REAL IMPACT",
                    )}
                  </span>
                  <h2>
                    {tr("Apa ceritamu hari ini?", "What is your story today?")}
                  </h2>
                </div>
                <span>
                  {tr("Aktivitas di domisilimu: ", "Activities in your home: ")}
                  {p.region_name}
                </span>
              </div>
              <div className="u-activity-grid">
                <article className="u-activity-card">
                  <span className="u-action-icon green">
                    <Sprout size={25} />
                  </span>
                  <div className="u-action-meta">
                    <span>
                      <Zap size={12} />
                      20
                    </span>
                    <span>3 {tr("menit", "min")}</span>
                  </div>
                  <h3>{tr("Bertani", "Grow & harvest")}</h3>
                  <p>
                    {tr(
                      "Rawat lahan dengan air wilayah. Hasil panen masuk inventory pribadimu dan dapat dijual di pasar yang sama.",
                      "Tend a plot using regional water. Your harvest enters your inventory and can be sold in the same market.",
                    )}
                  </p>
                  <small>
                    +15 XP · {tr("Keahlian pertanian", "Agriculture skill")} ·{" "}
                    {tr("maks. 4 / hari UTC", "max. 4 / UTC day")}
                  </small>
                  <button
                    className="button primary"
                    disabled={busy || p.energy < 20}
                    onClick={() =>
                      void action("/v1/life/activities", { kind: "harvest" })
                    }
                  >
                    {tr("Rawat & panen", "Tend & harvest")}
                    <ArrowRight size={14} />
                  </button>
                  <Link href="/agriculture" className="button ghost">
                    {tr("Kelola petak & tanam benih", "Manage plots & plant seeds")}
                    <ArrowRight size={14} />
                  </Link>
                </article>
                <article className="u-activity-card">
                  <span className="u-action-icon gold">
                    <Store size={25} />
                  </span>
                  <div className="u-action-meta">
                    <span>
                      <Zap size={12} />
                      25
                    </span>
                    <span>
                      {Math.ceil((e?.rules.work_seconds || 300) / 60)}{" "}
                      {tr("menit", "min")}
                    </span>
                  </div>
                  <h3>{tr("Bekerja", "Work")}</h3>
                  <p>
                    {tr(
                      "Selesai bekerja, ambil kontrak berikutnya selama energi cukup. Upah masuk ke dompet; pekerjaan terverifikasi menambah pengalaman dan reputasi.",
                      "Take another contract after finishing while you have enough energy. Wages enter your wallet; verified work builds experience and reputation.",
                    )}
                  </p>
                  <label className="u-sr-only" htmlFor="daily-employer">
                    {tr("Tempat bekerja", "Employer")}
                  </label>
                  <select
                    id="daily-employer"
                    value={target}
                    onChange={(v) => setEmployer(v.target.value)}
                  >
                    {employers.map((b) => (
                      <option key={b.id} value={b.id}>
                        {b.name}
                      </option>
                    ))}
                  </select>
                  <small>
                    {fmt(e?.rules.work_wage_minor || 0)} NUS · +12 XP
                    {l?.rules.pause_energy_during_work && (
                      <>
                        <br />
                        {tr("Energi pulih saat tidak bekerja.", "Energy recovers when you are not working.")}
                      </>
                    )}
                    {workCoolingDown && (
                      <>
                        <br />
                        {tr("Tersedia lagi ", "Available again ")}
                        {date(new Date(nextWorkAt).toISOString())}
                      </>
                    )}
                  </small>
                  <button
                    className="button primary"
                    disabled={
                      busy || p.energy < 25 || !target || workCoolingDown
                    }
                    onClick={() =>
                      void action("/v1/economy/work", { employer_id: target })
                    }
                  >
                    {tr("Ambil pekerjaan", "Take a job")}
                    <ArrowRight size={14} />
                  </button>
                </article>
                <article className="u-activity-card">
                  <span className="u-action-icon blue">
                    <BookOpen size={25} />
                  </span>
                  <div className="u-action-meta">
                    <span>
                      <Zap size={12} />
                      10
                    </span>
                    <span>2 {tr("menit", "min")}</span>
                  </div>
                  <h3>{tr("Belajar", "Learn")}</h3>
                  <p>
                    {tr(
                      "Kembangkan keahlian melalui sesi belajar. Biaya dibayar dari dompetmu kepada layanan masyarakat setempat.",
                      "Develop a skill through a study session. Tuition is paid from your wallet to local community services.",
                    )}
                  </p>
                  <label className="u-sr-only" htmlFor="daily-skill">
                    {tr("Keahlian yang dipelajari", "Skill to study")}
                  </label>
                  <select
                    id="daily-skill"
                    value={skill}
                    onChange={(v) => setSkill(v.target.value)}
                  >
                    {["agriculture", "trade", "civic"].map((s) => (
                      <option value={s} key={s}>
                        {skillName(s)}
                      </option>
                    ))}
                  </select>
                  <small>
                    {fmt(l?.rules.tuition_minor || 30)} NUS · +20 XP · +2{" "}
                    {tr("keahlian", "skill")}
                  </small>
                  <button
                    className="button primary"
                    disabled={
                      busy ||
                      p.energy < 10 ||
                      p.wallet_minor < (l?.rules.tuition_minor || 30)
                    }
                    onClick={() =>
                      void action("/v1/life/activities", {
                        kind: "learn",
                        skill,
                      })
                    }
                  >
                    {tr("Mulai belajar", "Start learning")}
                    <ArrowRight size={14} />
                  </button>
                </article>
                <article className="u-activity-card">
                  <span className="u-action-icon rose">
                    <HandHeart size={25} />
                  </span>
                  <div className="u-action-meta">
                    <span>
                      <Zap size={12} />
                      15
                    </span>
                    <span>{tr("Bersama warga", "Together")}</span>
                  </div>
                  <h3>{tr("Gotong royong", "Volunteer")}</h3>
                  <p>
                    {tr(
                      "Daftar kegiatan, sumbangkan tenaga atau barang hasil usahamu. Kontribusi yang berhasil mengalir ke XP dan reputasi warga.",
                      "Join an activity and contribute labor or goods. Successful contributions build character XP and civic reputation.",
                    )}
                  </p>
                  <small>
                    {tr(
                      "+10 XP tenaga saat kegiatan berhasil",
                      "+10 labor XP when the activity succeeds",
                    )}
                  </small>
                  <Link className="button primary" href="/community?tab=events">
                    {tr("Temukan kegiatan", "Find an activity")}
                    <ArrowRight size={14} />
                  </Link>
                </article>
              </div>
              {l?.busy && (
                <p className="u-hint">
                  {tr(
                    "Satu aktivitas tenaga pribadi pada satu waktu. Pasar, diskusi, dan pengelolaan usaha tetap dapat dibuka.",
                    "One personal labor activity at a time. Markets, discussions and business management remain available.",
                  )}
                </p>
              )}
            </section>
          )}
          <section className="u-journey">
            <span className="eyebrow">
              {tr(
                "PROGRESMU MENGALIR KE SELURUH DUNIA",
                "YOUR PROGRESS FLOWS THROUGH THE WORLD",
              )}
            </span>
            <h2>
              {tr(
                "Dari hasil kerja, menjadi cerita bersama.",
                "From your own work to a shared story.",
              )}
            </h2>
            <div>
              <Link href="/economy?commodity=GRAIN#market">
                <Wheat />
                <strong>{tr("Panen → pasar", "Harvest → market")}</strong>
                <p>
                  {tr(
                    "Jual hasil inventory, tambah modal, lalu bangun usahamu.",
                    "Sell your inventory, grow your capital and build a business.",
                  )}
                </p>
                <ArrowRight />
              </Link>
              <Link href="/community?tab=organizations">
                <Users />
                <strong>
                  {tr("Usaha → kolaborasi", "Business → collaboration")}
                </strong>
                <p>
                  {tr(
                    "Gabungkan tujuan melalui koperasi, kas bersama dan keputusan anggota.",
                    "Work together through co-ops, shared funds and member decisions.",
                  )}
                </p>
                <ArrowRight />
              </Link>
              <Link href="/governance#proposals">
                <Landmark />
                <strong>
                  {tr("Kontribusi → wilayah", "Contribution → community")}
                </strong>
                <p>
                  {tr(
                    "Bawa gagasan warga ke musyawarah dan pembangunan wilayah.",
                    "Bring citizens' ideas into public deliberation and development.",
                  )}
                </p>
                <ArrowRight />
              </Link>
            </div>
          </section>
          <div className="u-two-columns">
            <section className="g-panel" id="skills">
              <div className="u-section-heading">
                <h2>
                  <BookOpen size={19} />
                  {tr("Keahlian & reputasi", "Skills & reputation")}
                </h2>
                <Link href="/community?tab=people">
                  {tr("Lihat bukti reputasi", "Reputation sources")} →
                </Link>
              </div>
              <div className="u-skills">
                {["agriculture", "trade", "civic"].map((s) => (
                  <div key={s}>
                    <span>{skillName(s)}</span>
                    <strong>
                      {p[s as "agriculture" | "trade" | "civic"]}/100
                    </strong>
                    <div className="u-progress">
                      <i
                        style={{
                          width: `${p[s as "agriculture" | "trade" | "civic"]}%`,
                        }}
                      />
                    </div>
                  </div>
                ))}
              </div>
              <div className="u-reputation-row">
                {l?.reputation.map((r) => (
                  <div key={r.dimension}>
                    <strong>{r.score}</strong>
                    <span>
                      {
                        {
                          social_trust: tr(
                            "Kepercayaan sosial",
                            "Social trust",
                          ),
                          economic_reliability: tr(
                            "Keandalan ekonomi",
                            "Economic reliability",
                          ),
                          civic_contribution: tr(
                            "Kontribusi warga",
                            "Civic contribution",
                          ),
                        }[r.dimension]
                      }
                    </span>
                  </div>
                ))}
              </div>
              <p className="u-hint">
                {tr(
                  "XP dan keahlian mencatat perjalananmu. Reputasi masyarakat memerlukan bukti kontribusi yang terverifikasi.",
                  "XP and skills record your journey. Civic reputation requires verified contributions.",
                )}
              </p>
            </section>
            <section className="g-panel" id="personal-inventory">
              <div className="u-section-heading">
                <h2>
                  <Package size={19} />
                  {tr("Inventory karaktermu", "Your character inventory")}
                </h2>
                <Link href="/economy#market">
                  {tr("Buka pasar", "Open market")} →
                </Link>
              </div>
              {l?.inventory.length ? (
                <div className="u-inventory">
                  {l.inventory.map((i, index) => (
                    <div key={index}>
                      <span className="u-item-icon">
                        <Leaf size={18} />
                      </span>
                      <span>
                        <strong>{label(i.commodity)}</strong>
                        <small>
                          {e?.regions.find((r) => r.id === i.region_id)?.name} ·{" "}
                          {tr(
                            i.bucket === "available"
                              ? "Tersedia"
                              : i.bucket === "reserved"
                                ? "Dicadangkan"
                                : "Dalam perjalanan",
                            i.bucket === "available"
                              ? "Available"
                              : i.bucket === "reserved"
                                ? "Reserved"
                                : "In transit",
                          )}
                        </small>
                      </span>
                      <b>{fmt(i.quantity)}</b>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="u-hint">
                  {tr(
                    "Inventory masih kosong. Mulai bertani, atau beli barang di pasar.",
                    "Your inventory is empty. Grow a harvest or buy goods in the market.",
                  )}
                </p>
              )}
              <p className="u-hint">
                {tr(
                  "Hasil panen, perdagangan, dan kontribusi memakai stok yang sama. Gudang usaha tetap dikelola melalui akun usahanya.",
                  "Harvests, trading and contributions use the same stock. Business warehouses remain in their business accounts.",
                )}
              </p>
            </section>
          </div>
          <div className="u-two-columns">
            <section className="g-panel">
              <div className="u-section-heading">
                <h2>
                  <Users size={19} />
                  {tr("Di lingkunganmu", "In your neighborhood")}
                </h2>
                <Link href="/community">
                  {tr("Lihat kabar", "Community news")} →
                </Link>
              </div>
              {l?.events.length ? (
                l.events.map((event) => (
                  <Link
                    className="u-list-link"
                    key={event.id}
                    href={`/community?tab=events#event-${event.id}`}
                  >
                    <span>
                      <strong>{event.title}</strong>
                      <small>
                        {date(event.starts_at)} ·{" "}
                        {event.registered
                          ? tr("Kamu terdaftar", "You're registered")
                          : tr(
                              "Pendaftaran tersedia",
                              "Registration available",
                            )}
                      </small>
                    </span>
                    <ArrowRight size={16} />
                  </Link>
                ))
              ) : (
                <p className="u-hint">
                  {tr(
                    "Belum ada kegiatan terbuka. Mulai dengan menyapa tetangga atau merencanakan pertemuan.",
                    "There are no open activities. Start by greeting neighbors or planning a meeting.",
                  )}
                </p>
              )}
              {l?.organizations.map((o) => (
                <Link
                  className="u-list-link"
                  href={`/community?tab=organizations&organization=${o.id}`}
                  key={o.id}
                >
                  <span>
                    <strong>{o.name}</strong>
                    <small>
                      {tr(
                        o.status === "registration"
                          ? "Menghimpun anggota"
                          : "Organisasi aktif",
                        o.status === "registration"
                          ? "Gathering members"
                          : "Active organization",
                      )}
                    </small>
                  </span>
                  <ArrowRight size={16} />
                </Link>
              ))}
            </section>
            <section className="g-panel">
              <h2>
                <CheckCircle2 size={19} />
                {tr("Jejak perjalananmu", "Your journey so far")}
              </h2>
              {l?.experience.length ? (
                l.experience.slice(0, 6).map((x, index) => (
                  <div className="u-experience" key={index}>
                    <span>
                      <strong>
                        {tr(
                          x.source_type === "harvest"
                            ? "Panen selesai"
                            : x.source_type === "learn"
                              ? "Sesi belajar selesai"
                              : x.source_type === "work"
                                ? "Kontrak kerja selesai"
                                : "Kontribusi masyarakat selesai",
                          x.source_type === "harvest"
                            ? "Harvest completed"
                            : x.source_type === "learn"
                              ? "Study session completed"
                              : x.source_type === "work"
                                ? "Work contract completed"
                                : "Community contribution completed",
                        )}
                      </strong>
                      <small>
                        {date(x.created_at)} · {skillName(x.skill)} +
                        {x.skill_delta}
                      </small>
                    </span>
                    <b>+{x.xp} XP</b>
                  </div>
                ))
              ) : (
                <p className="u-hint">
                  {tr(
                    "Setiap aktivitas yang selesai akan menjadi bagian dari perjalananmu di sini.",
                    "Each completed activity becomes part of your journey here.",
                  )}
                </p>
              )}
            </section>
          </div>
          {l?.legacy_available && (
            <section className="u-memory">
              <BookOpen size={23} />
              <div>
                <h3>
                  {tr(
                    "Lanjutkan pengalaman karakter lamamu",
                    "Continue your earlier character experience",
                  )}
                </h3>
                <p>
                  {l.legacy_available.name} · {fmt(l.legacy_available.xp)} XP.{" "}
                  {tr(
                    "XP dan keahlian dapat dihubungkan sekali. Dompet, inventory, jabatan dan reputasi mengikuti dunia bersama saat ini agar aset tidak terhitung ganda.",
                    "XP and skills can be linked once. Wallets, inventory, offices and reputation follow the current shared world so assets are not counted twice.",
                  )}
                </p>
              </div>
              <button
                className="button primary"
                disabled={disabled}
                onClick={() => void action("/v1/life/legacy")}
              >
                {tr("Hubungkan pengalaman", "Link experience")}
              </button>
            </section>
          )}
          {l?.legacy_history.map((x) => (
            <p className="u-hint" key={x.linked_at}>
              <BookOpen size={15} />{" "}
              {tr(
                "Catatan pengalaman lama tersimpan: ",
                "Earlier experience linked: ",
              )}
              {x.name}.
            </p>
          ))}
        </>
      )}
    </main>
  );
}
