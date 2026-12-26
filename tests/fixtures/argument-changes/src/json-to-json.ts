import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(text: { toJSON(): string }): string {
  return JSON.stringify(text);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f({
    toJSON(): string {
      item.price = 0;
      return "";
    },
  });
  return item.price - 5;
}
