import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price: number;
}

let stored: PositiveOrZeroNumber = 1;

export function every(): number {
  let kept: number = 1;
  const offer = {
    get price(): number {
      return kept;
    },
    set price(next: number) {
      kept = next;
    },
  };
  const priced: Priced = offer;
  priced.price = -1;
  return kept;
}

export function loweredWrong(): void {
  const offer = {
    get price(): number {
      return stored;
    },
    set price(next: PositiveOrZeroNumber) {
      stored = next;
    },
  };
  const priced: Priced = offer;
  priced.price = -1;
}

class Offers {
  static get price(): number {
    return stored;
  }
  static set price(next: PositiveOrZeroNumber) {
    stored = next;
  }
}

export function staticWrong(): void {
  const priced: Priced = Offers;
  priced.price = -1;
}
