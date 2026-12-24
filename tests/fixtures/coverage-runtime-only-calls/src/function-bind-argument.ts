import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function kept(price: PositiveOrZeroNumber): number {
  return price;
}
export function bound(): () => number {
  return kept.bind(null, -1);
}
