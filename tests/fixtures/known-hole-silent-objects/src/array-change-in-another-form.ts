import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byCall(prices: PositiveOrZeroNumber[]): void {
  prices.push.call(prices, -1);
}
export function byApply(prices: PositiveOrZeroNumber[]): void {
  prices.push.apply(prices, [-1]);
}
export function byThePrototype(prices: PositiveOrZeroNumber[]): void {
  Array.prototype.push.call(prices, -1);
}
