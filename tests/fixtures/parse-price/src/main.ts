import type { NonNegative } from "@ts-contracts/types";

// A value from an input is a plain string. Parsing it with a guard proves
// the contract of the result.
export function parsePrice(raw: string): NonNegative {
  const n = Number(raw);
  if (!Number.isFinite(n) || n < 0) throw new Error("bad price");
  return n;
}

export function lineTotal(price: NonNegative, quantity: NonNegative): NonNegative {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

// The parsed values reach lineTotal with proven arguments.
export function totalOf(rawPrice: string, rawQuantity: string): NonNegative {
  return lineTotal(parsePrice(rawPrice), parsePrice(rawQuantity));
}
