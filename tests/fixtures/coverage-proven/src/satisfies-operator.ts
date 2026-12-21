import type { NonNegative } from "@easter-proven-ts/types";

interface Item {
  readonly price: NonNegative;
}

export function item(): Item {
  const result = { price: 1 } satisfies Item;
  return result;
}

export function itemWrong(): Item {
  const result = { price: -1 } satisfies Item;
  return result;
}
