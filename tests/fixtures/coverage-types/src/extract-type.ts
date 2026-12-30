import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Extract<PositiveOrZeroNumber | string, number> {
  return 1;
}

export function priceWrong(): Extract<PositiveOrZeroNumber | string, number> {
  return -1;
}
