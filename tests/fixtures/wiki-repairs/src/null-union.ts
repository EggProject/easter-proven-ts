import type { NonNegative } from "@easter-proven-ts/types";

export function knownPrice(price: NonNegative, isKnown: boolean): NonNegative | undefined {
  if (isKnown) {
    return price;
  }
  return undefined;
}
