import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

// CP403: the function setTimeout runs later holds the cart, and the cart is
// also returned: two mutable holders.

export function returnedAfterCapture(line: Item): Cart {
  const cart: Cart = { items: [] };
  setTimeout((): void => {
    cart.items.push(line);
  }, 0);
  return cart;
}

// CP403: the cart is read after the callback of then captured it.

export function readAfterCapture(): number {
  const cart: Cart = { items: [] };
  void Promise.resolve().then((): void => {
    cart.items.splice(0);
  });
  return cart.items.length;
}

// CP401: a function that captures its parameter in a function that runs later
// takes the cart from its caller.

function clearLater(cart: Cart): void {
  setTimeout((): void => {
    cart.items.splice(0);
  }, 0);
}

export function readAfterClearLater(cart: Cart): number {
  clearLater(cart);
  return cart.items.length;
}

// CP402: a variable declared outside the function cannot move away.

const shared: Cart = { items: [] };

export function givesTheSharedCart(): void {
  clearLater(shared);
}
