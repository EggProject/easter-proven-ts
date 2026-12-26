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
function lower(item: Loose): number {
  item.price = -1;
  return 0;
}
enum Total {
  One = lower(shared),
}
function change(): void {
  void Total.One;
}
export function use(): PositiveOrZeroNumber {
  change();
  return shared.price;
}
