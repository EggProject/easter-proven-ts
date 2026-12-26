import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
async function g(item: Item): Promise<Item> {
  return item;
}
function f(item: Item): void {
  g(item).then((value: Item): void => {
    value.price = 0;
  });
}
export async function use(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 5 };
  f(item);
  await Promise.resolve();
  await Promise.resolve();
  return item.price - 5;
}
