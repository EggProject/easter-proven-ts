import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };
type Pair = { first: Item; second: Item };

export function swapPair(pair: Pair): void {
  const price = pair.first.price;
  pair.first.price = pair.second.price;
  pair.second.price = price;
}
