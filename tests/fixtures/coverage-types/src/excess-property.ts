import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function item(): Item {
  const value = { price: 1, extra: 2 };
  return value;
}
export function itemWrong(): Item {
  const value = { price: -1, extra: 2 };
  return value;
}
