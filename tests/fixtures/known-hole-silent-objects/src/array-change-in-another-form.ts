import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byAQuotedName(prices: PositiveOrZeroNumber[]): void {
  prices["push"](-1);
}
interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAnOptionalParameter(prices?: PositiveOrZeroNumber[]): void {
  prices?.push(-1);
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
export function ofAnOptionalObject(basket?: Basket): void {
  if (basket !== undefined) {
    basket.prices.push(-1);
  }
}
export function ofAFieldBehindAQuestionMark(basket: Basket | undefined): void {
  basket?.prices.push(-1);
}
export function ofAParameterPattern({ prices }: Basket): void {
  prices.push(-1);
}
export function ofAGenericArray<Prices extends PositiveOrZeroNumber[]>(prices: Prices): void {
  prices.push(-1);
}
export function ofAGenericObject<Priced extends Basket>(basket: Priced): void {
  basket.prices.push(-1);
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
export function ofAnArrayOrAnother(prices: PositiveOrZeroNumber[] | undefined, other: PositiveOrZeroNumber[]): void {
  (prices ?? other).push(-1);
}
export function ofAMapValue(items: Map<string, PositiveOrZeroNumber[]>): void {
  const prices = items.get("tea");
  if (prices !== undefined) {
    prices.push(-1);
  }
}
export function ofEachMapValue(items: Map<string, PositiveOrZeroNumber[]>): void {
  for (const prices of items.values()) {
    prices.push(-1);
  }
}
export function ofEachSetElement(items: Set<PositiveOrZeroNumber[]>): void {
  for (const prices of items) {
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
export function ofAVariableAssignedInABranch(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  let chosen = first;
  if (!isFirst) {
    chosen = second;
  }
  chosen.push(-1);
}
export function ofAParameterAssignedInABranch(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  if (!isFirst) {
    first = second;
  }
  first.push(-1);
}
export function ofAVariableAssignedInALoop(first: PositiveOrZeroNumber[], rows: readonly PositiveOrZeroNumber[][]): void {
  let chosen = first;
  for (const row of rows) {
    chosen = row;
  }
  chosen.push(-1);
}
export function ofAnArrayPattern(rows: readonly PositiveOrZeroNumber[][]): void {
  const [prices] = rows;
  if (prices !== undefined) {
    prices.push(-1);
  }
}
export function ofAPatternInALoop(baskets: readonly Basket[]): void {
  for (const { prices } of baskets) {
    prices.push(-1);
  }
}
