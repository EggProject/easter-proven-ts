import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function iterated(): Iterable<Item> {
  return [{ price: -1 }];
}
export function* generated(): Generator<Item> {
  yield { price: -1 };
}
export async function priceOfPromise(item: Promise<Item>): Promise<number> {
  return (await item).price;
}
export async function settled(): Promise<Readonly<Item>> {
  return { price: -1 };
}
export function priceOfReference(item: WeakRef<Item>): number {
  const found = item.deref();
  return found === undefined ? 0 : found.price;
}
