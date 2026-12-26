import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface T {
  price: PositiveOrZeroNumber;
  lower(this: { price: number }): void;
}
const shared: T = {
  price: 5,
  lower(this: { price: number }): void {
    this.price = -1;
  },
};
export function use(): PositiveOrZeroNumber {
  shared.lower();
  return shared.price;
}
