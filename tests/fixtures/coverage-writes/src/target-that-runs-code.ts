import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function changed(item: Item): void {
  let next = -1;
  ((next = 2), item).price = next;
}

export function changedWrong(item: Item): void {
  let next = 1;
  ((next = -1), item).price = next;
}
