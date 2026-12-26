import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare global {
  interface Array<T> {
    firstPrice(): PositiveOrZeroNumber;
  }
}
export function read(prices: number[]): number {
  const price: PositiveOrZeroNumber = prices.firstPrice();
  return price;
}
