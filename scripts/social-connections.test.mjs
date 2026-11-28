import { test } from "node:test";
import assert from "node:assert/strict";
import { applyConnectionReceipt, isConnectionAction } from "../apps/web/lib/social-connections.ts";

const actor = "11111111-1111-4111-8111-111111111111", target = "22222222-2222-4222-8222-222222222222", third = "33333333-3333-4333-8333-333333333333";
const rid = "44444444-4444-4444-8444-444444444444";
const view = () => ({ actor_id: actor, profile: [{ actor_id: actor, name: "You" }],
  people: [{ id: target, name: "Neighbor" }, { id: third, name: "Other" }],
  relationships: [{ source_id: third, target_id: actor, kind: "follow", source_name: "Other", target_name: "You" }], friend_requests: [] });
test("confirmed follow updates immediately; unfollow preserves incoming relationships and original snapshot", () => {
  const original = view(), copy = structuredClone(original);
  const followed = applyConnectionReceipt(original, "follows", { target_id: target }, { following: true });
  assert.equal(followed.relationships.length, 2);
  assert.deepEqual(original, copy);
  assert.deepEqual(applyConnectionReceipt(followed, "follows", { target_id: target }, { following: false }).relationships, original.relationships);
  assert.equal(applyConnectionReceipt(original, "follows", { target_id: target }, {}), null);
});
test("friend request uses server direction and never reports a pending request as friendship", () => {
  const next = applyConnectionReceipt(view(), "friend-requests", { target_id: target },
    { id: rid, status: "pending", source_id: target, target_id: actor });
  assert.equal(next.friend_requests[0].source_id, target);
  assert.equal(next.friend_requests[0].target_id, actor);
  assert.equal(next.relationships.some(r => r.kind === "friend"), false);
  assert.equal(applyConnectionReceipt(view(), "friend-requests", { target_id: target }, { id: rid, status: "pending" }), null);
  assert.equal(applyConnectionReceipt(view(), "friend-requests", { target_id: target }, { id: rid, status: "pending", source_id: third, target_id: actor }), null);
});
test("only the recipient's confirmed accept converts a pending request into a friendship", () => {
  const pending = applyConnectionReceipt(view(), "friend-requests", { target_id: target },
    { id: rid, status: "pending", source_id: target, target_id: actor });
  const accepted = applyConnectionReceipt(pending, `friend-requests/${rid}/accept`, {}, { accepted: true });
  assert.equal(accepted.friend_requests.length, 0);
  assert.equal(accepted.relationships.filter(r => r.kind === "friend").length, 1);
  assert.equal(applyConnectionReceipt(pending, `friend-requests/${rid}/accept`, {}, { accepted: false }), null);
  const outgoing = applyConnectionReceipt(view(), "friend-requests", { target_id: target },
    { id: rid, status: "pending", source_id: actor, target_id: target });
  assert.equal(applyConnectionReceipt(outgoing, `friend-requests/${rid}/accept`, {}, { accepted: true }), null);
});
test("only relationship actions bypass unrelated global reloads", () => {
  assert.equal(isConnectionAction("follows"), true);
  assert.equal(isConnectionAction("friend-requests"), true);
  assert.equal(isConnectionAction(`friend-requests/${rid}/accept`), true);
  for (const path of ["blocks", "profile", "organizations/create", "notifications/read", "friend-requests/malformed/accept"]) assert.equal(isConnectionAction(path), false);
});
