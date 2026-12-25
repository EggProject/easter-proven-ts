import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function items(): Record<"tea", Item> {
  return { tea: { price: 1 } };
}

export function itemsWrong(): Record<"tea", Item> {
  return { tea: { price: -1 } };
}
