import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function label(item: Item): string {
  return item.price >= 0 ? "valid" : "impossible";
}

export function lastLabel(item: { price: number }, other: Item): string {
  if (!(item.price >= 0 && item.price < 9)) {
    return "valid";
  }
  let last = 0;
  for (let count = 0; count < 2; count++) {
    last = item.price;
    other.price;
  }
  return last >= 0 ? "valid" : "impossible";
}
