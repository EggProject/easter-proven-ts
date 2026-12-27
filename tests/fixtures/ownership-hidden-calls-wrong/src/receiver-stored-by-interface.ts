import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Real | undefined = undefined;
function touch(shelf: Real): void {
  if (kept !== undefined) {
    kept.price = 0;
  }
}
interface Shelf {
  price: PositiveOrZeroNumber;
  keep(): void;
}
export class Real {
  price: PositiveOrZeroNumber = 5;
  keep(): void {
    kept = this;
  }
}
function clear(shelf: Shelf): void {
  if (kept !== undefined) {
    kept.price = 0;
  }
}
export function use(shelf: Shelf): PositiveOrZeroNumber {
  shelf.keep();
  if (shelf.price !== 5) {
    return 0;
  }
  clear(shelf);
  return shelf.price - 5;
}
