import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: number } & { price: PositiveOrZeroNumber };

export function lowered(item: Item): number {
  item.price = 1;
  return item.price;
}

export function loweredWrong(item: Item): number {
  item.price = -1;
  return item.price;
}
