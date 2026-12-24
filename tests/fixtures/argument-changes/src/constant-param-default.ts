import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item {
  price: PositiveOrZeroNumber;
}
interface Loose {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const shared: Item = { price: 5 };
function pick(item: Loose = shared): Loose {
  return item;
}
function change(): void {
  pick().price = -1;
}
export function use(): PositiveOrZeroNumber {
  change();
  return shared.price;
}
