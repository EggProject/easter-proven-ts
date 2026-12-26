import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function inTheDefaultOfAPattern(
  item: Item,
  offer: { readonly price?: number },
): void {
  let last: number = 1;
  const { price = (last = -1) } = offer;
  item.price = last;
}
export function inTheDefaultOfAnElement(
  item: Item,
  prices: readonly number[],
): void {
  let last: number = 1;
  const [price = (last = -1)] = prices;
  item.price = last;
}
