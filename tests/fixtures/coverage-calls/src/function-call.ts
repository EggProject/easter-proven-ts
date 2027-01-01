import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function kept(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return price;
}
export function called(): PositiveOrZeroNumber {
  return kept.call(null, 1);
}
export function calledWrong(): PositiveOrZeroNumber {
  return kept.call(null, -1);
}
