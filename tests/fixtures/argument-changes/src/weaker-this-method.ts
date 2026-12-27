import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  price: PositiveOrZeroNumber = 5;
  lower(this: { price: number }): void {
    this.price = -1;
  }
}
export function use(t: T): PositiveOrZeroNumber {
  t.price = 5;
  t.lower();
  return t.price;
}
