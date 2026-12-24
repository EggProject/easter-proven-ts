import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Change = (price: PositiveOrZeroNumber) => PositiveOrZeroNumber;

export function halving(): Change {
  return (price: PositiveOrZeroNumber): PositiveOrZeroNumber => price / 2;
}
export function loweringWrong(): Change {
  return (price: PositiveOrZeroNumber): PositiveOrZeroNumber => price - 1;
}
