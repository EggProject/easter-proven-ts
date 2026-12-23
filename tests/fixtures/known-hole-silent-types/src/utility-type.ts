import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function free(): Readonly<Item> {
  return { price: -1 };
}
