import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstTier(): PositiveOrZeroNumber {
  const tiers = [1, 2, 3] as const;
  return tiers[0];
}

export function firstTierWrong(): PositiveOrZeroNumber {
  const tiers = [-1, 2, 3] as const;
  return tiers[0];
}

export function lowestRate(): PositiveOrZeroNumber {
  const rates = { high: 3, low: 1 } as const;
  return rates.low;
}

export function lowestRateWrong(): PositiveOrZeroNumber {
  const rates = { high: 3, low: -1 } as const;
  return rates.low;
}
