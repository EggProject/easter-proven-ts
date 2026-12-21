import type { NonNegative } from "@easter-proven-ts/types";

export abstract class Pricing {
  abstract price(): NonNegative;
}

export function priceOf(pricing: Pricing): NonNegative {
  return pricing.price();
}

export function priceOfWrong(pricing: Pricing): NonNegative {
  return pricing.price() - 1;
}
