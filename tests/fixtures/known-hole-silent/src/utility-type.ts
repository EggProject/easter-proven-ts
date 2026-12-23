import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

export function free(): Readonly<Item> {
  return { price: -1 };
}
