import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly prices: PositiveOrZeroNumber[];
}
export function ofAParameterPattern({ prices }: Basket): void {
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
export function ofEachSetElement(items: Set<PositiveOrZeroNumber[]>): void {
  for (const prices of items) {
    prices.push(-1);
  }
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
export function ofAPatternInALoop(baskets: readonly Basket[]): void {
  for (const { prices } of baskets) {
    prices.push(-1);
  }
}
export function ofAChosenArrayRight(isFirst: boolean, first: PositiveOrZeroNumber[], second: PositiveOrZeroNumber[]): void {
  (isFirst ? first : second).push(1);
}
export function ofAPatternInALoopRight(baskets: readonly Basket[]): void {
  for (const { prices } of baskets) {
    prices.push(1);
  }
}
