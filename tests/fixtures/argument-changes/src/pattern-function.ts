import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let later: () => void = (): void => {};
function run(item: Item): void {
  later();
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const source = {
    later: (): void => {
      item.price = 0;
    },
  };
  ({ later } = source);
  run(item);
  return item.price - 5;
}
