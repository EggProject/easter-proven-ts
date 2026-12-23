import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function shippingCost(weight: PositiveOrZeroNumber): number {
  return weight > 10 ? 20 : 5;
}

export function parcelPrice(weight: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return shippingCost(weight);
}
