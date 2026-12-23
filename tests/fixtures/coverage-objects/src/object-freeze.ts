import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function frozen(price: PositiveOrZeroNumber): Item {
  return Object.freeze({ price });
}
