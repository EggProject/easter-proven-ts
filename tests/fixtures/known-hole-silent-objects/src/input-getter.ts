import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function label(item: Item): string {
  return item.price >= 0 ? "valid" : "impossible";
}
