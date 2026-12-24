import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
interface Item {
  readonly fee: PositiveOrZeroNumber;
}
export function item(): Item {
  return { fee: 1, price: 1 };
}
export function itemWrong(): Item {
  return { fee: -1, price: 1 };
}
