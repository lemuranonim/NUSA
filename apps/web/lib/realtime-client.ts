import type { SupabaseClient } from "@supabase/supabase-js";
import type { AuthConfig } from "./auth-client";

export async function subscribePrivateInvalidations(config: AuthConfig, client: SupabaseClient | null, world: string, invalidate: () => void, cancelled: () => boolean) {
  const noop = () => {};
  // Auth being configured does not mean private Broadcast policies are deployed.
  // Missing flags from an older backend deliberately leave polling in control.
  if (!config.configured || config.realtime_enabled !== true || !client || cancelled()) return noop;
  const { data } = await client.auth.getSession();
  if (!data.session || cancelled()) return noop;
  await client.realtime.setAuth(data.session.access_token);
  if (cancelled()) return noop;
  const seen = new Set<string>();
  const receive = ({ payload }: { payload?: { event_id?: unknown; world_id?: unknown } }) => {
    if (cancelled() || !payload || typeof payload.event_id !== "string" || !payload.event_id || payload.event_id.length > 128 || payload.world_id !== world || seen.has(payload.event_id)) return;
    seen.add(payload.event_id); if (seen.size > 512) seen.delete(seen.values().next().value!);
    invalidate();
  };
  const channels = [`world:${world}`, `user:${data.session.user.id}`].map(topic => client.channel(topic, { config: { private: true } }).on("broadcast", { event: "invalidate" }, receive).subscribe());
  return () => { channels.forEach(channel => { void client.removeChannel(channel); }); };
}
