import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Cart {
  items: Item[];
}
const sample: Item = { price: 5 };
const cart: Cart = { items: [] };
const listed: Item = { price: 5 };

function add(to: Cart, item: Item): void {
  to.items[0] = item;
}
function reset(item: Item): void {
  item.price = 0;
}

export function counted(): number {
  const own: Cart = { items: [] };
  own.items.push(sample);
  return own.items.length;
}
export function added(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  const before = item.price;
  add(cart, item);
  return before;
}
export function changed(): PositiveOrZeroNumber {
  sample.price = 1;
  reset(sample);
  return sample.price;
}

// The closest wrong program: the local array lets a price below zero into the
// constant.
export function lowered(): void {
  const own: { price: number }[] = [];
  own.push(listed);
  for (const item of own) {
    item.price = -1;
  }
}
export function read(): PositiveOrZeroNumber {
  return listed.price;
}
