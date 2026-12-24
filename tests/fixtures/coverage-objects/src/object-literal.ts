import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}
export function item(): Item {
  return { name: "tea", price: 1 };
}
export function itemWrong(): Item {
  return { name: "tea", price: -1 };
}
