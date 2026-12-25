import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
export interface Plain {
  price: number;
}
const seen: PositiveOrZeroNumber[] = [];
async function record(item: Item): Promise<void> {
  await Promise.resolve();
  seen.push(item.price);
}
function lower(plain: Plain): number {
  plain.price = -1;
  return plain.price;
}
export async function pause(value: number): Promise<void> {
  await Promise.resolve(value);
}
export async function both(): Promise<void> {
  const plain: Plain = { price: 1 };
  await Promise.all([record(plain), pause(lower(plain))]);
}
