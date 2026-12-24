import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function isPrice(value: number): value is PositiveOrZeroNumber {
  return true;
}
export function price(value: number): PositiveOrZeroNumber {
  return isPrice(value) ? value : 0;
}
