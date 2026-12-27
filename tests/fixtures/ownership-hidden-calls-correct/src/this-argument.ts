import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Plain {
  price: number;
}
export function counted(total: Plain): number {
  [1, 2].forEach(function (this: Plain, one: number): void {
    this.price += one;
  }, total);
  const sum = [1, 2].reduce(
    (all: Plain, one: number): Plain => {
      all.price += one;
      return all;
    },
    { price: 0 },
  );
  total.price += sum.price;
  return total.price;
}
