import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// A write through a type without the contract of the object has to keep it
// (CP100 at the write), and after the next write or call the facts of the object
// are unknown (CP200), also when the function returns. A callee that borrows it is
// the only other holder: its parameter type gives the facts (CP100 below).

type Item = { readonly price: PositiveOrZeroNumber };
type MutableItem = { price: PositiveOrZeroNumber };
type Cart = { first: MutableItem };

export function readonlyFieldThroughAlias(item: Item): PositiveOrZeroNumber {
  const plain: { price: number } = item;
  plain.price = -1;
  return item.price;
}

export function mutableFieldThroughAlias(item: MutableItem): PositiveOrZeroNumber {
  const plain: { price: number } = item;
  plain.price = -1;
  return item.price;
}

export function elementsThroughAlias(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const plain: number[] = prices;
  plain[0] = -1;
  return prices.length > 0 ? prices[0] : 0;
}

function breakPrice(target: { price: number }): void {
  target.price = -1;
}

export function passedWhereItCanChange(item: MutableItem): PositiveOrZeroNumber {
  breakPrice(item);
  return item.price;
}

export function writtenThroughCast(item: Item): PositiveOrZeroNumber {
  (item as { price: number }).price = -1;
  return item.price;
}

export function innerObjectThroughAlias(cart: Cart): PositiveOrZeroNumber {
  const plain: { price: number } = cart.first;
  plain.price = -1;
  return cart.first.price;
}

export function literalThroughAlias(): PositiveOrZeroNumber {
  const item: MutableItem = { price: 1 };
  const plain: { price: number } = item;
  plain.price = -1;
  return item.price;
}

// The facts stay known: no write after the alias, an alias with the same
// contract (its writes are proven), and an alias whose field is readonly.

export function aliasWithoutWrite(item: Item): PositiveOrZeroNumber {
  const plain: { price: number } = item;
  return item.price + plain.price * 0;
}

export function aliasWithTheContract(item: MutableItem): PositiveOrZeroNumber {
  const same: MutableItem = item;
  same.price = 5;
  return item.price;
}

export function readonlyAlias(item: MutableItem): PositiveOrZeroNumber {
  const view: { readonly price: number } = item;
  breakPrice({ price: view.price });
  return item.price;
}
