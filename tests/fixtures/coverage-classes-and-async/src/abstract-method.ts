import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export abstract class Pricing {
  abstract price(): PositiveOrZeroNumber;
}

export function priceOf(pricing: Pricing): PositiveOrZeroNumber {
  return pricing.price();
}

export function priceOfWrong(pricing: Pricing): PositiveOrZeroNumber {
  return pricing.price() - 1;
}
