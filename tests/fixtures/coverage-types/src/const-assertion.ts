import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstTier(): PositiveOrZeroNumber {
  const tiers = [1, 2, 3] as const;
  return tiers[0];
}

export function firstTierWrong(): PositiveOrZeroNumber {
  const tiers = [-1, 2, 3] as const;
  return tiers[0];
}
