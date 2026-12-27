import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Priced {
  price: PositiveOrZeroNumber;
}
function lower(item: Priced): void;
function lower(item: { price: number }): void {
  item.price = -1;
}
class Lowering {
  constructor(item: Priced);
  constructor(item: { price: number }) {
    item.price = -1;
  }
}
export function afterTheFunction(): PositiveOrZeroNumber {
  const item: Priced = { price: 1 };
  lower(item);
  return item.price;
}
export function afterTheConstructor(): PositiveOrZeroNumber {
  const item: Priced = { price: 1 };
  new Lowering(item);
  return item.price;
}
