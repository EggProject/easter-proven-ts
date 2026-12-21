import type { NonNegative } from "@easter-proven-ts/types";

export function withDefault(amount: NonNegative = 0): NonNegative {
  return amount;
}

export function withDefaultWrong(amount: NonNegative = -1): NonNegative {
  return amount;
}
