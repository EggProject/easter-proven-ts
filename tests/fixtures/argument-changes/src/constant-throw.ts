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
let second: Loose = { price: 1 };
try {
  throw shared;
} catch (e) {
  second = e as Loose;
}
function change(): void {
  second.price = -1;
}
export function use(): PositiveOrZeroNumber {
  change();
  return shared.price;
}
