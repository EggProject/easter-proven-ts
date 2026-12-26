import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAnOptionalParameterAfterATest(prices?: PositiveOrZeroNumber[]): void {
  if (prices !== undefined) {
    prices.push(-1);
  }
}
export function elementOfAnOptionalParameter(prices?: PositiveOrZeroNumber[]): void {
  if (prices !== undefined) {
    prices[0] = -1;
  }
}
export function ofAnOptionalObject(basket?: Basket): void {
  if (basket !== undefined) {
    basket.prices.push(-1);
  }
}
export function ofAnArrayPattern(rows: readonly PositiveOrZeroNumber[][]): void {
  const [prices] = rows;
  if (prices !== undefined) {
    prices.push(-1);
  }
}
export function ofAMapValue(items: Map<string, PositiveOrZeroNumber[]>): void {
  const prices = items.get("tea");
  if (prices !== undefined) {
    prices.push(-1);
  }
}
export function ofAnOptionalParameterRight(prices?: PositiveOrZeroNumber[]): void {
  if (prices !== undefined) {
    prices.push(1);
  }
}
