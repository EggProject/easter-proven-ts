import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface Item {
  price: PositiveOrZeroNumber;
}

export function assigned(cart: Item, other: Item): PositiveNumber {
  let current: Item = cart;
  if (cart.price > 0) {
    current = other;
    return cart.price;
  }
  return current.price > 0 ? 1 : 2;
}

export function chosenByNullish(cart: Item, first: Item | undefined, second: Item): PositiveNumber {
  if (cart.price > 0) {
    const chosen = first ?? second;
    if (chosen.price > 5) {
      return 5;
    }
    return cart.price;
  }
  return 1;
}

export function chosenByAnd(cart: Item, first: Item | undefined, second: Item | undefined): PositiveNumber {
  if (cart.price > 0) {
    const chosen = first && second;
    if (chosen === undefined) {
      return 5;
    }
    return cart.price;
  }
  return 1;
}

export function afterLoop(cart: Item, values: readonly PositiveNumber[]): PositiveNumber {
  if (cart.price > 0) {
    let most: PositiveNumber = 1;
    for (const value of values) {
      most = value > most ? value : most;
    }
    return most > 3 ? cart.price : 1;
  }
  return 1;
}
