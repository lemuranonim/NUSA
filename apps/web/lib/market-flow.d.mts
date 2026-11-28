import type { EconOrder } from "./economy-types";
export function marketQuote(
  orders: EconOrder[],
  ownedActors: string[],
  side: "buy" | "sell",
  commodity: string,
): { price: number; quantity: number } | null;
export function orderOutcome(receipt: unknown): {
  filled: number;
  pending: number;
  released: number;
};
