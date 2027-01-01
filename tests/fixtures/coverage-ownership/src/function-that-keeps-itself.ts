import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

interface Item {
  price: number;
}

const saved: Item[] = [];
const later: (() => void)[] = [];

export function calledAgain(): void {
  const item: Item = { price: 1 };
  const count = function own(left: PositiveOrZeroInteger): void {
    if (left > 0 && left > item.price) {
      own(left - 1);
    }
  };
  count(2);
  saved.push(item);
}

export function storedByItselfWrong(): void {
  const item: Item = { price: 1 };
  const lower = function own(): void {
    later.push(own);
    item.price = 2;
  };
  lower();
  saved.push(item);
}
