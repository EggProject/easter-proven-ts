import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function item(): Item {
  const result = { price: 1 } satisfies Item;
  return result;
}

export function itemWrong(): Item {
  const result = { price: -1 } satisfies Item;
  return result;
}
