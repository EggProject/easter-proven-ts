import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function ofALiteral(): PositiveOrZeroNumber {
  const prices: number[] = [1];
  return prices[5] === undefined ? 1 : -1;
}
export function ofALiteralWrong(item: Item): void {
  const prices: number[] = [1];
  if (prices[5] === undefined) {
    item.price = -1;
  }
}
export function ofACopyWrong(item: Item, prices: readonly number[]): void {
  if ([...prices][0] === undefined) {
    item.price = -1;
  }
}
