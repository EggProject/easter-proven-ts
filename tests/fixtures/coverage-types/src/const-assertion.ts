import type { NonNegative } from "@easter-proven-ts/types";

export function firstTier(): NonNegative {
  const tiers = [1, 2, 3] as const;
  return tiers[0];
}

export function firstTierWrong(): NonNegative {
  const tiers = [-1, 2, 3] as const;
  return tiers[0];
}
