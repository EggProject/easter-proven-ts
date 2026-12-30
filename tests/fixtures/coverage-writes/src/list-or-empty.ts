import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function added(prices: PositiveOrZeroNumber[] | undefined): void {
  (prices ?? []).push(1);
}

export function addedToCopy(prices: PositiveOrZeroNumber[]): number {
  const copy = [...prices];
  copy.push(-1);
  return copy.length;
}

export function addedWrong(prices: PositiveOrZeroNumber[] | undefined): void {
  (prices ?? []).push(-1);
}
