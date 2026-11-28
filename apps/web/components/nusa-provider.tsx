"use client";
import { gameFetch } from "../lib/api-client";
import { usePathname, useRouter } from "next/navigation";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { EconView } from "../lib/economy-types";
import type { LifeView } from "../lib/life-types";
type Pending = { actor_id: string; path: string; body: unknown; key: string };
type MutationOptions = { refresh?: "all" | "none" };
type Context = {
  locale: "id" | "en";
  setLocale: (v: "id" | "en") => void;
  region: string;
  setRegion: (v: string) => void;
  economy: EconView | null;
  life: LifeView | null;
  state: string;
  refresh: () => Promise<void>;
  mutate: (path: string, body?: unknown, options?: MutationOptions) => Promise<unknown>;
  pending: Pending | null;
  retry: () => Promise<unknown>;
  now: number;
  working: boolean;
};
const NusaContext = createContext<Context | null>(null);
export function useNusa() {
  const v = useContext(NusaContext);
  if (!v) throw Error("NusaProvider required");
  return v;
}
export function notifyWorldChange() {
  window.dispatchEvent(new Event("nusa:changed"));
}
export function NusaProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname(), router = useRouter();
  const [locale, setLocale] = useState<"id" | "en">("id"),
    [region, setRegion] = useState(""),
    [economy, setEconomy] = useState<EconView | null>(null),
    [life, setLife] = useState<LifeView | null>(null),
    [state, setState] = useState("loading"),
    [ready, setReady] = useState(false),
    [now, setNow] = useState(0),
    [working, setWorking] = useState(false),
    [pending, setPending] = useState<Pending | null>(null);
  const seq = useRef(0),
    offset = useRef(0),
    actor = useRef(""),
    lock = useRef(false),
    pendingRef = useRef<Pending | null>(null),
    csrf = useRef("");
  const refresh = useCallback(async () => {
    const n = ++seq.current;
    try {
      const r = await gameFetch("/v1/economy", { cache: "no-store" });
      if (r.status === 401 || r.status === 403) {
        if (n !== seq.current) return;
        const old = pendingRef.current;
        if (old) sessionStorage.setItem(`nusa-unconfirmed:${old.actor_id}`, JSON.stringify(old));
        pendingRef.current = null; setPending(null); sessionStorage.removeItem("nusa-unified-pending");
        actor.current = ""; csrf.current = ""; setLife(null); setEconomy(null); setState("restricted"); return;
      }
      if (!r.ok) throw Error();
      const e: EconView = await r.json();
      if (n !== seq.current) return;
      if (actor.current !== (e.player_id || "")) {
        setLife(null);
        const old = pendingRef.current;
        if (old && old.actor_id !== (e.player_id || "")) {
          sessionStorage.setItem(
            `nusa-unconfirmed:${old.actor_id}`,
            JSON.stringify(old),
          );
          sessionStorage.removeItem("nusa-unified-pending");
          pendingRef.current = null;
          setPending(null);
        }
        actor.current = e.player_id || "";
        if (actor.current && !pendingRef.current) {
          try {
            const saved = JSON.parse(
              sessionStorage.getItem(`nusa-unconfirmed:${actor.current}`) ||
                "null",
            );
            if (saved?.actor_id === actor.current) {
              pendingRef.current = saved;
              setPending(saved);
            }
          } catch {}
        }
      }
      csrf.current = e.csrf_token || "";
      if (!e.authenticated) {
        setEconomy(e);
        setLife(null);
        setState("anonymous");
        setRegion((old) =>
          e.regions.some((r) => r.id === old)
            ? old
            : e.regions.find((r) => r.code === "SUMBERJATI")?.id ||
              e.regions[0]?.id ||
              "",
        );
        return;
      }
      const lr = await gameFetch("/v1/life", { cache: "no-store" });
      if (n !== seq.current) return;
      if (lr.status === 401 || lr.status === 403) {
        setLife(null);
        setEconomy(null);
        setState("restricted");
        return;
      }
      if (!lr.ok) throw Error();
      const l: LifeView = await lr.json();
      if (n !== seq.current) return;
      setEconomy(e);
      setLife(l);
      offset.current = Date.parse(l.server_time) - Date.now();
      setNow(Date.now() + offset.current);
      setState("ready");
      setRegion((old) =>
        e.regions.some((r) => r.id === old)
          ? old
          : l.profile[0]?.region_id || e.regions[0]?.id || "",
      );
    } catch {
      if (n === seq.current) setState("offline");
    }
  }, []);
  useEffect(() => {
    const l = /^\/(id|en)(?:\/|$)/.exec(window.location.pathname)?.[1] || localStorage.getItem("nusa-locale"),
      r = localStorage.getItem("nusa-region");
    if (l === "id" || l === "en") setLocale(l);
    if (r) setRegion(r);
    try {
      const p = JSON.parse(
        sessionStorage.getItem("nusa-unified-pending") || "null",
      );
      if (
        p &&
        typeof p.path === "string" &&
        p.path.startsWith("/v1/") &&
        typeof p.actor_id === "string" &&
        typeof p.key === "string"
      ) {
        pendingRef.current = p;
        setPending(p);
      }
    } catch {}
    setReady(true);
    void refresh();
    const poll = setInterval(() => void refresh(), 8000),
      clock = setInterval(() => setNow(Date.now() + offset.current), 1000);
    const changed = () => void refresh();
    window.addEventListener("nusa:changed", changed);
    return () => {
      seq.current++;
      clearInterval(poll);
      clearInterval(clock);
      window.removeEventListener("nusa:changed", changed);
    };
  }, [refresh]);
  useEffect(() => {
    const value = /^\/(id|en)(?:\/|$)/.exec(pathname)?.[1];
    if (value === "id" || value === "en") setLocale(value);
  }, [pathname]);
  useEffect(() => { document.documentElement.lang = locale === "en" ? "en" : "id"; }, [locale]);
  useEffect(() => {
    if (ready) {
      localStorage.setItem("nusa-locale", locale);
      document.documentElement.lang = locale;
    }
  }, [locale, ready]);
  useEffect(() => {
    if (ready && region) localStorage.setItem("nusa-region", region);
  }, [region, ready]);
  const mutate = useCallback(
    async (path: string, body: unknown = {}, options: MutationOptions = {}) => {
      if (lock.current || state !== "ready")
        throw Error("connection_unavailable");
      const old = pendingRef.current;
      if (old && old.actor_id !== actor.current) throw Error("session_changed");
      if (
        old &&
        (old.path !== path || JSON.stringify(old.body) !== JSON.stringify(body))
      )
        throw Error("unconfirmed_action");
      const p = old || {
        actor_id: actor.current,
        path,
        body,
        key: crypto.randomUUID(),
      };
      pendingRef.current = p;
      setPending(p);
      sessionStorage.setItem("nusa-unified-pending", JSON.stringify(p));
      lock.current = true;
      setWorking(true);
      try {
        const r = await gameFetch(path, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-CSRF-Token": csrf.current,
            "Idempotency-Key": p.key,
          },
          body: JSON.stringify(body),
        });
        const v = await r.json();
        if (r.status < 500) {
          pendingRef.current = null;
          setPending(null);
          sessionStorage.removeItem("nusa-unified-pending");
          sessionStorage.removeItem(`nusa-unconfirmed:${p.actor_id}`);
        }
        if (!r.ok) throw Error(v.error || "action_unconfirmed");
        if (options.refresh !== "none") {
          await refresh();
          window.dispatchEvent(new Event("nusa:refresh"));
        }
        return v;
      } finally {
        lock.current = false;
        setWorking(false);
      }
    },
    [state, refresh],
  );
  const retry = useCallback(() => {
    const p = pendingRef.current;
    return p ? mutate(p.path, p.body) : Promise.resolve(null);
  }, [mutate]);
  // Recovery owns no game data. Keep its completion state mounted while sign-out
  // changes the actor; gameplay modules still remount across player identities.
  const recoveryPage = /^\/(id|en)\/account\/recovery\/?$/.test(pathname);
  return (
    <NusaContext.Provider
      value={{
        locale,
        setLocale: (value) => {
          setLocale(value);
          const bare = pathname.replace(/^\/(id|en)(?=\/|$)/, "") || "/";
          router.replace(`/${value}${bare === "/" ? "" : bare}${window.location.search}${window.location.hash}`);
        },
        region,
        setRegion,
        economy,
        life,
        state,
        refresh,
        mutate,
        pending,
        retry,
        now,
        working,
      }}
    >
      <div key={recoveryPage ? "password-recovery" : actor.current || "guest"}>
        {ready ? (
          children
        ) : (
          <div className="u-boot" role="status">
            NUSA…
          </div>
        )}
      </div>
    </NusaContext.Provider>
  );
}
