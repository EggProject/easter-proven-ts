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
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
const reader = {
  lookAt(item: Item): void {
    return undefined;
  },
};
reader.lookAt = (item: Item): void => {
  saved.push(item);
};
export function made(): Item {
  const item: Item = { price: 1 };
  reader.lookAt(item);
  return item;
}
