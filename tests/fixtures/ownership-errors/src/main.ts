import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

function addItem(cart: Owned<Cart>, item: Owned<Item>): Cart {
  cart.items.push(item);
  return cart;
}

function consume(item: Owned<Item>): number {
  return item.price;
}

// CP401: a variable is used after it was moved into an Owned parameter.

export function usedAfterMove(cart: Owned<Cart>): number {
  const item: Item = { price: 1 };
  const filled = addItem(cart, item);
  return item.price + filled.items.length;
}

export function movedInOneBranch(cart: Owned<Cart>, add: boolean): number {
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

// CP402: a value the function only borrows is moved.

export function movesABorrowedParameter(cart: Owned<Cart>, item: Item): Cart {
  return addItem(cart, item);
}

export function movesAPartOfABorrowedParameter(cart: Cart): number {
  return cart.items.length > 0 ? consume(cart.items[0]) : 0;
}

export function movesACapturedValue(): number {
  const item: Item = { price: 1 };
  const read = (): number => item.price;
  return consume(item) + read();
}

export function capturedByAnEscapingFunction(item: Item): void {
  setTimeout((): void => {
    item.price = 0;
  }, 0);
}

// CP403: a second live holder of a value the function only borrows.

let lastItem: Item | undefined = undefined;

export function storesInAModuleVariable(item: Item): void {
  lastItem = item;
}

export function storesInAnotherObject(cart: Cart, item: Item): void {
  cart.items.push(item);
}

export function returnsABorrowedParameter(item: Item): Item {
  return item;
}

export function returnsInANewObject(item: Item): Cart {
  return { items: [item] };
}

function emptyBoth(target: Cart, source: Item[]): void {
  target.items.splice(0);
  source.splice(0);
}

export function lentTwice(cart: Cart): void {
  emptyBoth(cart, cart.items);
}
