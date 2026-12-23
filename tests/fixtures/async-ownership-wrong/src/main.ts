import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

// The part of an async function after an await runs after the function has
// returned its promise to the caller, so it is a function that runs later.

type Cart = { items: PositiveOrZeroNumber[] };

async function pause(): Promise<void> {
  return undefined;
}

// CP402: the cart is borrowed, and the part after the await uses it while
// the caller can act on it again (see actsWhileWaiting).
export async function addLater(cart: Cart, price: PositiveOrZeroNumber): Promise<void> {
  await pause();
  cart.items.push(price);
}

export function actsWhileWaiting(): number {
  const cart: Cart = { items: [] };
  void addLater(cart, 1);
  cart.items.splice(0);
  return cart.items.length;
}

// CP402: this is an implicit parameter without Owned.
export class Basket {
  items: PositiveOrZeroNumber[] = [];

  async addLater(price: PositiveOrZeroNumber): Promise<void> {
    await pause();
    this.items.push(price);
  }
}

// CP402: an await in an earlier iteration of the loop.
export async function addEach(cart: Cart, prices: readonly PositiveOrZeroNumber[]): Promise<void> {
  for (const price of prices) {
    cart.items.push(price);
    await pause();
  }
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

// CP401: the cart moved into the async function.
export async function addOwned(cart: Owned<Cart>, price: PositiveOrZeroNumber): Promise<Cart> {
  await pause();
  cart.items.push(price);
  return cart;
}

export function usedAfterMove(): number {
  const cart: Cart = { items: [] };
  void addOwned(cart, 1);
  return cart.items.length;
}
