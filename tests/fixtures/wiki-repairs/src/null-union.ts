import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function knownPrice(price: PositiveOrZeroNumber, isKnown: boolean): PositiveOrZeroNumber | undefined {
  if (isKnown) {
    return price;
  }
  return undefined;
}
