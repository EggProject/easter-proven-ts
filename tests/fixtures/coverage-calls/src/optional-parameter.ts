import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(price?: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price === undefined ? 0 : price;
}
export function knownWrong(price?: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price === undefined ? -1 : price;
}
