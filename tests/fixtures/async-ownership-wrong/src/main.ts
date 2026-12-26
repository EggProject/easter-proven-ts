import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The part of an async function after an await runs after the function has
// returned its promise to the caller, so the function holds what that part
// uses until the promise settles.

type Cart = { items: PositiveOrZeroNumber[] };

async function pause(): Promise<void> {
  return undefined;
}

export async function addLater(cart: Cart, price: PositiveOrZeroNumber): Promise<void> {
  await pause();
  cart.items.push(price);
}

// CP401: the caller changes the cart while the part after the await still
// holds it.
export function actsWhileWaiting(): number {
  const cart: Cart = { items: [] };
  void addLater(cart, 1);
  cart.items.splice(0);
  return cart.items.length;
}

export class Basket {
  items: PositiveOrZeroNumber[] = [];

  async addLater(price: PositiveOrZeroNumber): Promise<void> {
    await pause();
    this.items.push(price);
  }
}

// CP401: this is a parameter too.
export function readsTheReceiver(basket: Basket): number {
  void basket.addLater(1);
  return basket.items.length;
}

export async function addEach(cart: Cart, prices: readonly PositiveOrZeroNumber[]): Promise<void> {
  for (const price of prices) {
    cart.items.push(price);
    await pause();
  }
}

// CP401: an await in an earlier iteration of the loop.
export function readsWhileEachIsAdded(cart: Cart): number {
  void addEach(cart, [1, 2]);
  return cart.items.length;
}

// CP403: two calls that change one cart after an await run side by side.
export async function addsTwice(cart: Cart): Promise<void> {
  await Promise.all([addLater(cart, 1), addLater(cart, 2)]);
}

// CP403: an async function that waits holds the cart it captures, and the
// cart is used afterwards.
export function startedHere(): number {
  const cart: Cart = { items: [] };
  void (async (): Promise<void> => {
    await pause();
    cart.items.push(1);
  })();
  return cart.items.length;
}

export async function addAndReturn(cart: Cart, price: PositiveOrZeroNumber): Promise<Cart> {
  await pause();
  cart.items.push(price);
  return cart;
}

// CP401: the promise is not awaited.
export function usedAfterMove(): number {
  const cart: Cart = { items: [] };
  void addAndReturn(cart, 1);
  return cart.items.length;
}
