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
class Carrier extends Error {
  carried: Item = { price: 0 };
}
function fail(item: Item): void {
  const carrier = new Carrier();
  carrier.carried = item;
  throw carrier;
}
export function made(): Item {
  const item: Item = { price: 1 };
  try {
    fail(item);
  } catch (error) {
    if (error instanceof Carrier) {
      saved.push(error.carried);
    }
  }
  return item;
}
