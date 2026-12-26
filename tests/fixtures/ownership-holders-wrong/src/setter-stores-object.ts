import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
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
export class Sized {
  price: PositiveOrZeroNumber = 1;
  set givenSize(value: number) {
    saved.push(this);
  }
}
export function read(item: Sized): PositiveOrZeroNumber {
  item.givenSize = 1;
  spoil();
  return item.price;
}
