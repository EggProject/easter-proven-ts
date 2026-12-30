import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function swapped(pair: [PositiveOrZeroNumber, PositiveOrZeroNumber]): void {
  pair.reverse();
}

export function reversed(pair: [PositiveOrZeroNumber, number]): void {
  pair.reverse();
}
