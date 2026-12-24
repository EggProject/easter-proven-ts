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
interface Box {
  t: T;
}
export function use(box: Box): PositiveOrZeroNumber {
  box.t.lower();
  return box.t.price;
}
