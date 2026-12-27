import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Awaited<Promise<PositiveOrZeroNumber>> {
  return 1;
}

export function priceWrong(): Awaited<Promise<PositiveOrZeroNumber>> {
  return -1;
}
