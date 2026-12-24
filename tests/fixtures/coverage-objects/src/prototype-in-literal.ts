import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function item(): Item {
  const base = { price: 1 };
  return { __proto__: base } as unknown as Item;
}
