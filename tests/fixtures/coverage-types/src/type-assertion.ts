import type { NonNegative } from "@easter-proven-ts/types";

export function asserted(amount: NonNegative): NonNegative {
  return (amount + 1) as NonNegative;
}

export function assertedWrong(amount: NonNegative): NonNegative {
  return (amount - 1) as NonNegative;
}
