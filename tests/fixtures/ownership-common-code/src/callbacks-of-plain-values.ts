import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function measured(
  names: string[],
  length: (name: string) => number,
): number {
  let sum = 0;
  for (const size of names.map(length)) {
    sum += size;
  }
  return sum + names.length;
}

export function sorted(
  names: string[],
  compare: (first: string, second: string) => number,
): string[] {
  const copy = [...names];
  copy.sort(compare);
  return copy;
}

// The closest wrong program: the callback gets the mutable elements, so it can
// keep one of them.
export function kept(items: Item[], keep: (item: Item) => boolean): number {
  const found = items.filter(keep);
  return found.length + items.length;
}

// A callback of one text can still get the array as its third argument and
// change it, so what was known about the array is lost.
export function changed(
  prices: PositiveOrZeroNumber[],
  look: (price: number) => void,
): PositiveOrZeroNumber {
  if (prices.length !== 2) {
    return 0;
  }
  prices.forEach(look);
  return prices.length - 2;
}
export function emptying(
  price: number,
  index?: number,
  prices?: number[],
): void {
  prices?.pop();
}
