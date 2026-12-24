import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare enum Tier {
  Free = 0,
}
export function price(): PositiveOrZeroNumber {
  return Tier.Free;
}
