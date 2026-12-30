import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: number;
}
export function changed(): PositiveOrZeroNumber {
  const item: Item = { price: -1 };
  const alias = item;
  alias.price = 1;
  return alias.price;
}
export function changedWrong(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  const alias = item;
  alias.price = -1;
  return alias.price;
}
