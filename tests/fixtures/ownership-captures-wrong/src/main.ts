import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

// CP403: the function setTimeout runs later holds the cart, and the cart is
// also returned: two mutable holders.

export function returnedAfterCapture(line: Owned<Item>): Cart {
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

// CP402: a borrowed cart cannot move into a function that runs later.

export function capturesABorrow(cart: Cart): void {
  setTimeout((): void => {
    cart.items.splice(0);
  }, 0);
}
