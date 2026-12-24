import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): PositiveOrZeroNumber {
  // @ts-ignore
  return 1;
}
export function priceWrong(): PositiveOrZeroNumber {
  // @ts-ignore
  return -1;
}
