// The code of the package proves the declared results, also a condition that its types do not state.
import { lengthOf, named, priceOf } from "price-tools";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(amount: number): PositiveOrZeroNumber {
  return priceOf(amount);
}

export function size(text: string): PositiveOrZeroNumber {
  return lengthOf(text);
}

export function label(name: string | undefined): string {
  return named(name);
}
