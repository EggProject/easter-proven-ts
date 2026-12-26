import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
async function f(item: Item): Promise<void> {
  const [value] = await Promise.all([item]);
  value.price = 0;
}
export async function use(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 5 };
  await f(item);
  return item.price - 5;
}
