import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function itemsByName(): { [name: string]: Item } {
  return { tea: { price: -1 } };
}
