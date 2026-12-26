import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function defined(): PositiveOrZeroNumber {
  const item: { price?: number } = {};
  Object.defineProperties(item, { price: { value: 1 } });
  return item.price === undefined ? 0 : item.price;
}
