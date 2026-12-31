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
export function add(amount: PositiveOrZeroNumber): void {
  total = amount;
  [last] = [1];
  shared = 1;
  Prices.lowest = 1;
}
