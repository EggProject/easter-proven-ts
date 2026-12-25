import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Exclude<PositiveOrZeroNumber | string, string> {
  return 1;
}

export function priceWrong(): Exclude<PositiveOrZeroNumber | string, string> {
  return -1;
}
