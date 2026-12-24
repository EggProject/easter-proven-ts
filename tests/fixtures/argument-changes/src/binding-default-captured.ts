import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const tasks: (() => void)[] = [];
export function use(): number {
  const item: Item = { price: 5 };
  const source: { value?: Item } = {};
  tasks.push((): void => {
    const { value = item } = source;
    value.price = 0;
  });
  return item.price;
}
