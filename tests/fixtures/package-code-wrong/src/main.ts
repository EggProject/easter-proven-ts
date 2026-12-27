// The types of the package promise more than its code gives.
import { countOf, nameOf, negativeOf, parsePrice } from "price-tools";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(text: string): PositiveOrZeroNumber {
  return parsePrice(text);
}

export function negative(amount: number): PositiveOrZeroNumber {
  return negativeOf(amount);
}

export function name(code: string): string {
  return nameOf(code);
}

export function count(text: string): number {
  return countOf(text);
}
