import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
type Held = { later: () => void };
let kept: Held | undefined;
function run(item: Item): void {
  if (kept !== undefined) {
    kept.later();
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  function later(): void {
    item.price = 0;
  }
  kept = { later };
  run(item);
  return item.price - 5;
}
