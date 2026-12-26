import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

interface Cart {
  first?: Item;
}

const saved: Item[] = [];

export function kept(): () => void {
  const cart: Cart = {};
  return (): void => {
    const item: Item = { price: 1 };
    cart.first = item;
    saved.push({ price: item.price });
    cart.first.price = 2;
  };
}

export function keptWrong(): () => void {
  const cart: Cart = {};
  return (): void => {
    const item: Item = { price: 1 };
    cart.first = item;
    saved.push(item);
    if (cart.first !== undefined) {
      cart.first.price = 2;
    }
  };
}
