import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function label(item: Item): string {
  return item.price >= 0 ? "valid" : "impossible";
}
