import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): PositiveOrZeroNumber {
  return ((): PositiveOrZeroNumber => 1)();
}
export function priceWrong(): PositiveOrZeroNumber {
  return ((): PositiveOrZeroNumber => 1)() - 2;
}
