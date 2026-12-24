import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let total: PositiveOrZeroNumber = 0;

export function subtract(amount: PositiveOrZeroNumber): void {
  total = total - amount - 1;
}

export function current(): number {
  return total;
}

let count: PositiveOrZeroNumber = 0;
let last: PositiveOrZeroNumber = 0;
export let shared: PositiveOrZeroNumber = 0;

export function countDown(): number {
  count--;
  return count;
}

export function assignedByAPattern(): number {
  [last] = [-1];
  return last;
}

export function lowerShared(): void {
  shared = -1;
}

namespace Prices {
  export let lowest: PositiveOrZeroNumber = 0;
  export function lower(): void {
    lowest = -1;
  }
}

export function lowestAfterAWrite(): number {
  Prices.lower();
  return Prices.lowest;
}

export function lowestWrittenOutside(): number {
  Prices.lowest = -2;
  return Prices.lowest;
}
const kept: PositiveOrZeroNumber[] = [1];
let replaced: PositiveOrZeroNumber[] = [1];
const store: { readonly prices: PositiveOrZeroNumber[] } = { prices: [1] };

export function pushedToAConstant(): number {
  kept.push(-1);
  return kept[1]!;
}

export function writtenInAVariable(): number {
  replaced[0] = -1;
  return replaced[0]!;
}

export function pushedToAField(): number {
  store.prices.push(-1);
  return store.prices[1]!;
}

export function filledInAConstant(): number {
  kept.fill(-1);
  return kept[0]!;
}
