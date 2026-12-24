import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: (() => void) | undefined;
function run(item: Item): void {
  if (kept !== undefined) {
    kept();
  }
}
export function use(): PositiveOrZeroNumber {
  let item: Item = { price: 1 };
  kept = (): void => {
    item.price = 0;
  };
  item = { price: 5 };
  run(item);
  return item.price - 5;
}
