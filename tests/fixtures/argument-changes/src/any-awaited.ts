import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
async function f(item: Item): Promise<void> {
  const a: any = item;
  const n: number = await a;
  (n as unknown as Item).price = 0;
}
export async function use(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 5 };
  await f(item);
  return item.price - 5;
}
