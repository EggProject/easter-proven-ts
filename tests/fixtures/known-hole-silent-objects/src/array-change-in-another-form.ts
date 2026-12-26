import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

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
export function ofAGenericArray<Prices extends PositiveOrZeroNumber[]>(prices: Prices): void {
  prices.push(-1);
}
export function byCall(prices: PositiveOrZeroNumber[]): void {
  prices.push.call(prices, -1);
}
export function byApply(prices: PositiveOrZeroNumber[]): void {
  prices.push.apply(prices, [-1]);
}
export function byThePrototype(prices: PositiveOrZeroNumber[]): void {
  Array.prototype.push.call(prices, -1);
}
export function byReflect(prices: PositiveOrZeroNumber[]): void {
  Reflect.apply(prices.push, prices, [-1]);
}
