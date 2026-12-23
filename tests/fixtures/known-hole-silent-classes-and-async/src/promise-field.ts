import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };
type Order = { item: Promise<Item> };

export function ordered(): Order {
  return { item: Promise.resolve({ price: -1 }) };
}
