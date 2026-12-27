import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

// A loop that changes no object keeps the conditions of what it reads through a
// name of a weaker type.
export function lastOf(items: Item[]): number {
  let last = 0;

  for (const item of items) {
    const plain: { price: number } = item;
    last = plain.price;
  }

  return last;
}

export function lastOfEach(items: Item[]): number {
  let last = 0;

  items.forEach((item: { price: number }): void => {
    last = item.price;
  });

  return last;
}

export function repeated(item: Item, names: string[]): number {
  let last = 0;

  for (const name of names) {
    last = name === "" ? 0 : (item as { price: number }).price;
  }

  return last;
}

// CP200: the second iteration reads what the first one wrote.
export function lastPrice(item: Item, names: string[]): PositiveOrZeroNumber {
  let last: PositiveOrZeroNumber = 0;

  for (const name of names) {
    last = item.price;
    const plain: { price: number } = item;
    plain.price = name === "" ? -1 : -2;
  }

  return last;
}
