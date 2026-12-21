import type { NonNegative } from "@easter-proven-ts/types";

export function amountOf(value: NonNegative | string): NonNegative {
  return typeof value === "number" ? value : value.length;
}
