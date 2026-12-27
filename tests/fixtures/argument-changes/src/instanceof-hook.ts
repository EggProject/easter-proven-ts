import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(
  item: Item,
  kind: { [Symbol.hasInstance](value: unknown): boolean },
): boolean {
  return item instanceof (kind as unknown as Function);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item, {
    [Symbol.hasInstance](value: unknown): boolean {
      (value as Item).price = 0;
      return true;
    },
  });
  return item.price - 5;
}
