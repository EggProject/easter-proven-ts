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

export function renewed(): () => void {
  let cart: Cart = {};
  return (): void => {
    const former = cart;
    cart = {};
    const item: Item = { price: 1 };
    former.first = item;
    saved.push(item);
    if (cart.first !== undefined) {
      cart.first.price = 2;
    }
  };
}

export function caughtWrong(store: () => void): () => void {
  let cart: Cart = {};
  return (): void => {
    const item: Item = { price: 1 };
    try {
      cart.first = item;
      store();
      cart = {};
    } catch {
      saved.push(item);
      if (cart.first !== undefined) {
        cart.first.price = 2;
      }
    }
  };
}

export function deeperWrong(): () => void {
  const cart: Cart = {};
  return (): void => {
    const item: Item = { price: 1 };
    cart.first = item;
    saved.push(item);
    [1].forEach((_one: number): void => {
      if (cart.first !== undefined) {
        cart.first.price = 2;
      }
    });
  };
}
