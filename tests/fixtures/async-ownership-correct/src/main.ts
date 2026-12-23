import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

// An async function may use after an await what it owns, and what it borrows
// before its first await.

type Cart = { items: PositiveOrZeroNumber[] };
type Frozen = { readonly items: readonly PositiveOrZeroNumber[] };

async function pause(): Promise<void> {
  return undefined;
}

// The cart is owned: the part after the await is its only holder.
export async function addOwned(cart: Owned<Cart>, price: PositiveOrZeroNumber): Promise<Cart> {
  await pause();
  cart.items.push(price);
  return cart;
}

// The borrowed cart is used only before the first await.
export async function countThenWait(cart: Cart): Promise<number> {
  const count = cart.items.length;
  await pause();
  return count;
}

// A deeply readonly borrow cannot be changed through this parameter.
export async function countLater(cart: Frozen): Promise<number> {
  await pause();
  return cart.items.length;
}

// The caller gets the cart back from the promise.
export async function filled(): Promise<number> {
  const cart = await addOwned({ items: [] }, 1);
  return cart.items.length;
}

// A local cart the async function creates is its own after an await.
export async function local(price: PositiveOrZeroNumber): Promise<Cart> {
  const cart: Cart = { items: [] };
  await pause();
  cart.items.push(price);
  return cart;
}
