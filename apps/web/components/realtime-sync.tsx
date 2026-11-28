"use client";
import { useEffect } from "react";
import { authClient, authConfig } from "../lib/auth-client";
import { subscribePrivateInvalidations } from "../lib/realtime-client";
import { useNusa } from "./nusa-provider";

export function RealtimeSync() {
  const n = useNusa(), world = n.life?.world_id;
  useEffect(() => {
    if (!world) return;
    let cancelled = false, dispose: (() => void) | undefined;
    void (async () => {
      const config = await authConfig(); if (!config.realtime_enabled || cancelled) return;
      const client = await authClient();
      dispose = await subscribePrivateInvalidations(config, client, world, () => window.dispatchEvent(new Event("nusa:changed")), () => cancelled);
      if (cancelled) dispose();
    })().catch(() => { /* Confirmed API polling remains the recovery path. */ });
    return () => { cancelled = true; dispose?.(); };
  }, [world, n.economy?.player_id]);
  return null;
}
