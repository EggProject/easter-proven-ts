import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
const seen: PositiveOrZeroNumber[] = [];
async function record(item: Item): Promise<void> {
  await Promise.resolve();
  seen.push(item.price);
}
export async function both(): Promise<void> {
  const first: Item = { price: 1 };
  const second: Item = { price: 2 };
  await Promise.all([record(first), record(second)]);
  second.price = 3;
}
