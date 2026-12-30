import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): NonNullable<PositiveOrZeroNumber | undefined> {
  return 1;
}

export function priceWrong(): NonNullable<PositiveOrZeroNumber | undefined> {
  return -1;
}
