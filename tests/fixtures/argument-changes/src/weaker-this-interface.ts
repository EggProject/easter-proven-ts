import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface T {
  price: PositiveOrZeroNumber;
  lower(this: { price: number }): void;
}
export function use(): PositiveOrZeroNumber {
  const t: T = {
    price: 5,
    lower(this: { price: number }): void {
      this.price = -1;
    },
  };
  t.lower();
  return t.price;
}
