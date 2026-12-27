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
interface Cart {
  item: Item;
}
class T {
  step(item: Item): void {
    item.price = 1;
  }
}
class L extends T {
  override step(item: Loose): void {
    item.price = -5;
  }
}
const t: T = new L();
export function use(): PositiveOrZeroNumber {
  const cart: Cart = { item: { price: 5 } };
  t.step(cart.item);
  return cart.item.price;
}
