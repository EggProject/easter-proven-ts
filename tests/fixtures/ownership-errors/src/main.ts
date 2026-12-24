import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

function addItem(cart: Cart, item: Item): Cart {
  cart.items.push(item);
  return cart;
}

let lastItem: Item | undefined = undefined;

function consume(item: Item): number {
  const price = item.price;
  lastItem = item;
  return price;
}

// CP401: a variable is used after it was moved into a parameter the function
// stores.

export function usedAfterMove(cart: Cart): number {
  const item: Item = { price: 1 };
  const filled = addItem(cart, item);
  return item.price + filled.items.length;
}

export function movedInOneBranch(cart: Cart, add: boolean): number {
  const item: Item = { price: 1 };
  if (add) {
    addItem(cart, item);
  }
  return item.price;
}

export function movedInALoop(count: number): number {
  const item: Item = { price: 1 };
  let total = 0;
  for (let index = 0; index < count; index++) {
    total = consume(item);
  }
  return total;
}

// CP401: the function that stores the value is called by another function.

function consumeThroughAnother(item: Item): number {
  return consume(item);
}

export function usedAfterTheOther(): number {
  const item: Item = { price: 1 };
  consumeThroughAnother(item);
  return item.price;
}

function consumeFirst(cart: Cart): number {
  return cart.items.length > 0 ? consume(cart.items[0]) : 0;
}

export function usedAfterAPartOfIt(cart: Cart): number {
  consumeFirst(cart);
  return cart.items.length;
}

// CP402: a value the function does not hold alone is moved.

const sharedItem: Item = { price: 1 };

export function movesAModuleVariable(): number {
  return consume(sharedItem);
}

export function movesACapturedValue(): number {
  const item: Item = { price: 1 };
  const read = (): number => item.price;
  return consume(item) + read();
}

// CP403: a second live holder of a value.

export function returnsAModuleVariable(): Item {
  return sharedItem;
}

export function returnsItInANewObject(): Cart {
  return { items: [sharedItem] };
}

function emptyBoth(target: Cart, source: Item[]): void {
  target.items.splice(0);
  source.splice(0);
}

export function lentTwice(cart: Cart): void {
  emptyBoth(cart, cart.items);
}
