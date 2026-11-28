// A quick trade must never quote the player's own accounts or unrelated goods.
export function marketQuote(orders, ownedActors, side, commodity) {
  const owned = new Set(ownedActors);
  const opposite = side === "buy" ? "sell" : "buy";
  const eligible = orders.filter(
    (order) =>
      order.side === opposite &&
      order.commodity === commodity &&
      !owned.has(order.actor_id) &&
      Number.isSafeInteger(order.price_minor) &&
      order.price_minor > 0 &&
      Number.isSafeInteger(order.remaining) &&
      order.remaining > 0,
  );
  if (!eligible.length) return null;
  const price = (side === "buy" ? Math.min : Math.max)(
    ...eligible.map((order) => order.price_minor),
  );
  return {
    price,
    quantity: eligible
      .filter((order) => order.price_minor === price)
      .reduce((sum, order) => sum + order.remaining, 0),
  };
}

// A successful request can still be wholly unfilled, partial, or waiting.
export function orderOutcome(receipt) {
  const { quantity, remaining, status } = receipt || {};
  if (
    !Number.isSafeInteger(quantity) ||
    quantity < 1 ||
    !Number.isSafeInteger(remaining) ||
    remaining < 0 ||
    remaining > quantity ||
    !["open", "filled", "cancelled"].includes(status) ||
    (status === "filled" && remaining !== 0)
  )
    throw Error("unconfirmed_action");
  return {
    filled: quantity - remaining,
    pending: status === "open" ? remaining : 0,
    released: status === "cancelled" ? remaining : 0,
  };
}
