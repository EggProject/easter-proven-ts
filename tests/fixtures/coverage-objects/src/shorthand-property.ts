import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function item(price: PositiveOrZeroNumber): Item {
  return { price };
}
export function itemWrong(price: number): Item {
  return { price };
}
