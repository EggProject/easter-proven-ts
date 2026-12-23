import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// A value from an input is a plain string. Parsing it with a guard proves
// the contract of the result.
export function parsePrice(raw: string): PositiveOrZeroNumber {
  const parsed = Number(raw);
  if (!Number.isFinite(parsed) || parsed < 0) throw new Error("bad price");
  return parsed;
}

export function lineTotal(
  price: PositiveOrZeroNumber,
  quantity: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  const total = price * quantity;
  if (total === Infinity) {
    throw new RangeError("line total too large");
  }
  return total;
}

// The parsed values reach lineTotal with proven arguments.
export function totalOf(rawPrice: string, rawQuantity: string): PositiveOrZeroNumber {
  return lineTotal(parsePrice(rawPrice), parsePrice(rawQuantity));
}
