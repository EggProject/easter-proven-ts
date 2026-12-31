import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function ofNull(item: Item, prices: readonly (PositiveOrZeroNumber | null)[]): void {
  prices.forEach((price: number | null = 5): void => {
    item.price = price === null ? -1 : price;
  });
}

export function ofWrite(item: Item, prices: readonly (PositiveOrZeroNumber | undefined)[]): void {
  let written: number = 0;
  prices.forEach((_price: number | undefined = (written = -1)): void => {
    item.price = written;
  });
}
