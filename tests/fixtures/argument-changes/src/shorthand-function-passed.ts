import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}

type Held = { later: () => void };
function run(held: Held): void {
  held.later();
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  function later(): void {
    item.price = 0;
  }
  run({ later });
  return item.price - 5;
}
