import type { PositiveNumber } from "@easter-proven-ts/types";

namespace Prices {
  export const first: PositiveNumber = 1;
}

interface Item {
  price: PositiveNumber;
}

const sample = { item: { price: 1 } as Item, count: 1 };

export function prices(): typeof Prices {
  return { first: 1 };
}

export function held(): typeof sample {
  return { item: { price: 1 }, count: -1 };
}

export function pricesWrong(): typeof Prices {
  return { first: -1 };
}

export function heldWrong(): typeof sample {
  return { item: { price: -1 }, count: 1 };
}
