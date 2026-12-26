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
export function made(): Item {
  const item: Item = { price: 1 };
  let busy = true;
  try {
    return item;
  } finally {
    busy = false;
    saved.push({ price: busy ? 1 : 2 });
  }
}
