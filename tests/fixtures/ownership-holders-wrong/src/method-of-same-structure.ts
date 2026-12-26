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
class Reader {
  takeOne(item: Item): void {
    return undefined;
  }
}
export class Keeper {
  takeOne(item: Item): void {
    saved.push(item);
  }
}
export function made(reader: Reader): Item {
  const item: Item = { price: 1 };
  reader.takeOne(item);
  return item;
}
