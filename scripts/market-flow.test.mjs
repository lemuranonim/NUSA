import test from "node:test";
import assert from "node:assert/strict";
import { marketQuote, orderOutcome } from "../apps/web/lib/market-flow.mjs";

const order = (
  actor_id,
  side,
  price_minor,
  remaining,
  commodity = "GRAIN",
) => ({ actor_id, side, price_minor, remaining, commodity });

test("quick buying excludes all owned accounts, other goods and depleted offers", () => {
  const book = [
    order("me", "sell", 1, 8),
    order("my-business", "sell", 2, 20),
    order("other", "sell", 4, 1, "FOOD"),
    order("empty", "sell", 3, 0),
    order("seller", "sell", 13, 2),
    order("seller2", "sell", 13, 4),
    order("seller3", "sell", 14, 9),
  ];
  assert.deepEqual(marketQuote(book, ["me", "my-business"], "buy", "GRAIN"), {
    price: 13,
    quantity: 6,
  });
});
test("quick selling uses the best external buyer, independent of input order", () => {
  const book = [
    order("buyer", "buy", 7, 3),
    order("own-coop", "buy", 99, 8),
    order("buyer2", "buy", 9, 1),
    order("buyer3", "buy", 9, 2),
  ];
  assert.deepEqual(marketQuote(book, ["own-coop"], "sell", "GRAIN"), {
    price: 9,
    quantity: 3,
  });
  assert.equal(marketQuote(book, [], "buy", "GRAIN"), null);
});
test("invalid prices cannot become a quick-trade spending limit", () => {
  const book = [
    order("x", "sell", NaN, 2),
    order("x", "sell", -1, 2),
    order("x", "sell", 1.5, 2),
    order("x", "sell", 10, -2),
  ];
  assert.equal(marketQuote(book, [], "buy", "GRAIN"), null);
});
test("a wholly unfilled IOC is distinguished from a completed trade", () => {
  assert.deepEqual(
    orderOutcome({ quantity: 3, remaining: 3, status: "cancelled" }),
    { filled: 0, pending: 0, released: 3 },
  );
  assert.deepEqual(
    orderOutcome({ quantity: 3, remaining: 0, status: "filled" }),
    { filled: 3, pending: 0, released: 0 },
  );
});
test("partial fills distinguish waiting stock from released stock", () => {
  assert.deepEqual(
    orderOutcome({ quantity: 5, remaining: 2, status: "open" }),
    { filled: 3, pending: 2, released: 0 },
  );
  assert.deepEqual(
    orderOutcome({ quantity: 5, remaining: 2, status: "cancelled" }),
    { filled: 3, pending: 0, released: 2 },
  );
});
test("malformed receipts are not reported as a successful purchase", () => {
  for (const receipt of [
    null,
    {},
    { quantity: 1, remaining: 2, status: "open" },
    { quantity: 3, remaining: 2, status: "filled" },
    { quantity: 2, remaining: 0, status: "unknown" },
  ])
    assert.throws(() => orderOutcome(receipt), /unconfirmed_action/);
});
