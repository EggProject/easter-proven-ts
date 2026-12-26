import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
async function f(t: { then(done: (n: number) => void): void }): Promise<void> {
  await t;
}
export async function use(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 5 };
  await f({
    then(done: (n: number) => void): void {
      item.price = 0;
      done(1);
    },
  });
  return item.price - 5;
}
