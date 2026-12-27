import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Low {
  low: number;
}
function f(low: Low): number {
  const { low: got } = low;
  return got;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f({
    get low(): number {
      item.price = 0;
      return 1;
    },
  });
  return item.price - 5;
}
