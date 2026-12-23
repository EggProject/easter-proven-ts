import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function knownPrice(price: PositiveOrZeroNumber, isKnown: boolean): PositiveOrZeroNumber | null {
  if (isKnown) {
    return price;
  }
  return null;
}
