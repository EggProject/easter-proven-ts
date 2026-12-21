import type { NonNegative } from "@easter-proven-ts/types";

export function reduced(amount: NonNegative): NonNegative {
  if (amount < 1) {
    throw new RangeError("amount below 1");
  }
  return amount - 1;
}

export function reducedWrong(amount: NonNegative): NonNegative {
  if (amount < 0.5) {
    throw new RangeError("amount below 0.5");
  }
  return amount - 1;
}
