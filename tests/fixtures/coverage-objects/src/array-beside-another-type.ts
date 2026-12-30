import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function correct(prices: PositiveOrZeroNumber[] | null): void {
  if (prices !== null) {
    prices.push(1);
  }
}
export function ofANullableArray(prices: PositiveOrZeroNumber[] | null): void {
  if (prices !== null) {
    prices.push(-1);
  }
}
export function ofANullableField(basket: { readonly prices: PositiveOrZeroNumber[] | null }): void {
  if (basket.prices !== null) {
    basket.prices.push(-1);
  }
}
export function ofAnArrayOrAString(prices: PositiveOrZeroNumber[] | string): void {
  if (typeof prices !== "string") {
    prices.push(-1);
  }
}
export function ofAnArrayOrANumber(prices: PositiveOrZeroNumber[] | PositiveOrZeroNumber): void {
  if (Array.isArray(prices)) {
    prices.push(-1);
  }
}
