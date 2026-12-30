import type { PositiveNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveNumber;
}

function made(): Item {
  return { price: 1 };
}

export class Shop {
  item = made();
  items = [made()];
  held = { item: made(), count: 1 };
  last = Math.random() > 0.5 ? made() : null;
}

export function shop(): Shop {
  const opened = new Shop();
  opened.item.price = 2;
  opened.held.count = -1;
  return opened;
}

export function price(open: Shop): PositiveNumber {
  return open.item.price;
}

export function itemWrong(): Shop {
  return { item: { price: -1 }, items: [], held: { item: made(), count: 1 }, last: null };
}

export function listedWrong(open: Shop): void {
  open.items.push({ price: -1 });
}

export function heldWrong(open: Shop): void {
  open.held.item = { price: -1 };
}

export function lastWrong(open: Shop): void {
  open.last = { price: -1 };
}
