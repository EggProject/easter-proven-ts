import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Held {
  inner: () => void;
}
function make(item: Item): Held {
  function inner(): void {
    item.price = 0;
  }
  return { inner };
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const held = make(item);
  held.inner();
  return item.price - 5;
}
