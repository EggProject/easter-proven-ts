import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function removed(): PositiveOrZeroNumber[] {
  const prices: PositiveOrZeroNumber[] = [1, 2];
  delete prices[0];
  return prices;
}
