import type { SocialView } from "./social-types";

export type ConnectionPending = { path: string; target_id: string };
export function isConnectionAction(path: string): boolean {
  return path === "follows" || path === "friend-requests" ||
    /^friend-requests\/[0-9a-f-]{36}\/accept$/i.test(path);
}

// Apply only a successful server receipt. Never predict a friendship before
// consent, or guess the direction of a simultaneous incoming friend request.
export function applyConnectionReceipt(view: SocialView, path: string,
  body: unknown, receipt: Record<string, unknown>): SocialView | null {
  const request = body && typeof body === "object" ? body as Record<string, unknown> : {};
  const name = (actor: string) => view.profile.find(p => p.actor_id === actor)?.name ||
    view.people.find(p => p.id === actor)?.name;
  const actor = view.actor_id;
  const target = request.target_id;
  if (path === "follows") {
    if (typeof target !== "string" || target === actor || typeof receipt.following !== "boolean" || !name(target)) return null;
    const relationships = view.relationships.filter(r => !(r.kind === "follow" && r.source_id === actor && r.target_id === target));
    if (receipt.following) relationships.push({ kind: "follow", source_id: actor, target_id: target,
      source_name: name(actor) || "", target_name: name(target)! });
    return { ...view, relationships };
  }
  if (path === "friend-requests") {
    const source = receipt.source_id, destination = receipt.target_id;
    if (typeof target !== "string" || typeof receipt.id !== "string" ||
      typeof source !== "string" || typeof destination !== "string" || source === destination ||
      !((source === actor && destination === target) || (destination === actor && source === target)) ||
      !name(target) || !["pending", "accepted"].includes(String(receipt.status))) return null;
    const friend_requests = view.friend_requests.filter(r =>
      !([r.source_id, r.target_id].includes(actor) && [r.source_id, r.target_id].includes(target)));
    if (receipt.status === "pending") friend_requests.push({ id: receipt.id, source_id: source,
      target_id: destination, source_name: name(source) || "", target_name: name(destination) || "", status: "pending" });
    else return addFriend({ ...view, friend_requests }, target, name);
    return { ...view, friend_requests };
  }
  const match = /^friend-requests\/([0-9a-f-]{36})\/accept$/i.exec(path);
  if (match && receipt.accepted === true) {
    const pending = view.friend_requests.find(r => r.id === match[1] && r.target_id === actor && r.status === "pending");
    if (!pending || !name(pending.source_id)) return null;
    return addFriend({ ...view, friend_requests: view.friend_requests.filter(r => r.id !== pending.id) }, pending.source_id, name);
  }
  return null;
}

function addFriend(view: SocialView, target: string, name: (id: string) => string | undefined): SocialView {
  const [source_id, target_id] = [view.actor_id, target].sort();
  const relationships = view.relationships.filter(r => !(r.kind === "friend" &&
    [r.source_id, r.target_id].includes(source_id) && [r.source_id, r.target_id].includes(target_id)));
  relationships.push({ kind: "friend", source_id, target_id, source_name: name(source_id) || "", target_name: name(target_id) || "" });
  return { ...view, relationships };
}
