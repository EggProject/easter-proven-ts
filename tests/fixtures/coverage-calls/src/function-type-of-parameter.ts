import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const store: (value: number) => string = (value: PositiveOrZeroNumber): string => String(value >= 0);

function kept(price: PositiveOrZeroNumber): number {
  return price;
}

export function visited(): void {
  [-1].forEach(kept);
}

export function asserted(): number {
  return (kept as (price: number) => number)(-1);
}
export const storeCorrect: (value: PositiveOrZeroNumber) => string = (value: number): string => String(value);
export function visitedCorrectly(prices: readonly PositiveOrZeroNumber[]): void {
  prices.forEach(kept);
}
export function visitedInAPattern(rows: readonly { readonly cell: { readonly price: number } }[]): void {
  rows.forEach(({ cell: { price } }: { readonly cell: { readonly price: PositiveOrZeroNumber } }): void => {
    console.log(price);
  });
}
export function visitedWithAnIndex(prices: readonly number[]): void {
  prices.forEach((price: number, index: PositiveOrZeroNumber): void => {
    console.log(price, index);
  });
}
export function keeperOf(
  make: () => (price: PositiveOrZeroNumber) => number,
): () => (price: number) => number {
  return make;
}
class StrictKeeper {
  keep(price: PositiveOrZeroNumber): number {
    return price;
  }
}
export function keeperClass(): new () => { keep(price: number): number } {
  return StrictKeeper;
}
class WideKeeper {
  keep(price: number): number {
    return price;
  }
}
export function keeperClassCorrect(): new () => { keep(price: PositiveOrZeroNumber): number } {
  return WideKeeper;
}
