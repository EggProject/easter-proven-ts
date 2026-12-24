import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byAQuotedName(prices: PositiveOrZeroNumber[]): void {
  prices["push"](-1);
}
export function byAnOptionalCall(prices?: PositiveOrZeroNumber[]): void {
  prices?.push(-1);
}
export function afterANonNullAssertion(prices?: PositiveOrZeroNumber[]): void {
  prices!.push(-1);
}
export function ofAChosenArray(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  (isFirst ? first : second).push(-1);
}
export function elementOfAChosenArray(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  (isFirst ? first : second)[0] = -1;
}
export function ofAStoredChoice(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  const chosen = isFirst ? first : second;
  chosen.push(-1);
}
export function ofAMapValue(items: Map<string, PositiveOrZeroNumber[]>): void {
  const prices = items.get("tea");
  if (prices !== undefined) {
    prices.push(-1);
  }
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
export function byObjectAssign(prices: PositiveOrZeroNumber[]): void {
  Object.assign(prices, [-1]);
}
