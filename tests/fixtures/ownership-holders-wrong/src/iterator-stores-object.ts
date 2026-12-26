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
export class Counted {
  price: PositiveOrZeroNumber = 1;
  *[Symbol.iterator](): Generator<number> {
    saved.push(this);
    yield 1;
  }
}
export function read(item: Counted): PositiveOrZeroNumber {
  for (const step of item) {
    if (step > 4) {
      return 0;
    }
  }
  spoil();
  return item.price;
}
