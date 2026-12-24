import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function last(items: readonly Item[]): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (const { price } of items) {
    found = price;
  }
  return found;
}
