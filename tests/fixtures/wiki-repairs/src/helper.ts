import type { NonNegative } from "@easter-proven-ts/types";

function shippingCost(weight: NonNegative): NonNegative {
  return weight > 10 ? 20 : 5;
}

export function parcelPrice(weight: NonNegative): NonNegative {
  return shippingCost(weight);
}
