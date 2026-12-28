import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function first(found: boolean): Item | null {
  if (found) {
    return { price: 1 };
  }
  return null;
}
export function firstWrong(): Item | null {
  return { price: -1 };
}
