import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

export function itemsByName(): { [name: string]: Item } {
  return { tea: { price: -1 } };
}
