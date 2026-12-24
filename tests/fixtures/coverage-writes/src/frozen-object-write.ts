import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  const item = Object.freeze({ price: 1 });
  Reflect.set(item, "price", -1);
  return item.price;
}
