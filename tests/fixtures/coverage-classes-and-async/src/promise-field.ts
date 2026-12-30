import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Order = { item: Promise<Item> };

export function ordered(): Order {
  return { item: Promise.resolve({ price: -1 }) };
}
