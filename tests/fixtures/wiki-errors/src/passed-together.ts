import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Pair = { first: Item; second: Item };

function swap(first: Item, second: Item): void {
  const price = first.price;
  first.price = second.price;
  second.price = price;
}

export function swapPair(pair: Pair): void {
  swap(pair.first, pair.second);
}
