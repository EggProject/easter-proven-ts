import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

// The cart moves into the function setTimeout runs later, and nothing else
// uses it afterwards.

export function scheduled(line: Item): void {
  const cart: Cart = { items: [] };
  setTimeout((): void => {
    cart.items.push(line);
  }, 0);
}

// The count is a number, read before the capture: it has no holder.

export function countedBeforeTheCapture(): number {
  const cart: Cart = { items: [] };
  const count = cart.items.length;
  setTimeout((): void => {
    cart.items.splice(0);
  }, 0);
  return count;
}

// A parameter can move into a function that runs later: the caller gives it
// away.

export function capturedParameter(cart: Cart): void {
  setTimeout((): void => {
    cart.items.splice(0);
  }, 0);
}

// A readonly array cannot be changed, so two holders of it are allowed.

export function readonlyCapture(prices: readonly PositiveOrZeroNumber[]): number {
  setTimeout((): void => {
    console.log(prices.length);
  }, 0);
  return prices.length;
}

// A callback of an array method runs during the call.

export function countedDuringTheCall(cart: Cart, limit: PositiveOrZeroNumber): number {
  return cart.items.filter((item: Item): boolean => item.price < limit).length + cart.items.length;
}
