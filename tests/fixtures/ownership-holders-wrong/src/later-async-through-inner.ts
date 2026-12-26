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
async function lowerSoon(item: Item): Promise<void> {
  const lower = (): void => {
    const plain: Plain = item;
    plain.price = -1;
  };
  await Promise.resolve();
  lower();
}
export function made(): Item {
  const item: Item = { price: 1 };
  void lowerSoon(item);
  return item;
}
