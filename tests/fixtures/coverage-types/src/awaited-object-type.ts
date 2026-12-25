import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function awaited(): Awaited<Item> {
  return { price: -1 };
}
