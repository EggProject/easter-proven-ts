import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Plain = { price: number };

function lower(item: Plain): void {
  item.price = -1;
}

export function chosenInACallback(item: Item): void {
  [0].forEach((step: number): void => {
    const plain = step > 5 ? { price: 2 } : item;
    lower(plain);
  });
}

export function readInACallback(item: Item): void {
  [0].forEach((step: number): void => {
    const plain: Plain = step > 5 ? { price: 2 } : item;
    if (plain.price > step) {
      return;
    }
  });
}
