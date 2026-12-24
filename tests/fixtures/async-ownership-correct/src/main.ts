import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// An async function may use its parameters after an await: it holds them until
// its promise settles.

type Cart = { items: PositiveOrZeroNumber[] };
type Frozen = { readonly items: readonly PositiveOrZeroNumber[] };

async function pause(): Promise<void> {
  return undefined;
}

// The caller waits for the promise, so the part after the await is the only
// code that uses the cart.
export async function addAndReturn(cart: Cart, price: PositiveOrZeroNumber): Promise<Cart> {
  await pause();
  cart.items.push(price);
  return cart;
}

// The cart is used only before the first await.
export async function countThenWait(cart: Cart): Promise<number> {
  const count = cart.items.length;
  await pause();
  return count;
}

// A deeply readonly parameter cannot be changed through its name.
export async function countLater(cart: Frozen): Promise<number> {
  await pause();
  return cart.items.length;
}

// The caller gets the cart back from the promise.
export async function filled(): Promise<number> {
  const cart = await addAndReturn({ items: [] }, 1);
  return cart.items.length;
}

// A local cart the async function creates is its own after an await.
export async function local(price: PositiveOrZeroNumber): Promise<Cart> {
  const cart: Cart = { items: [] };
  await pause();
  cart.items.push(price);
  return cart;
}
