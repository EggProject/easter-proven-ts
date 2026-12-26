import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Trap {
  price: number = 1;
  *[Symbol.iterator](): Generator<number> {
    this.price = -1;
    yield 1;
  }
}
function f(trap: Trap): number {
  let sum = 0;
  for (const n of trap) {
    sum += n;
  }
  return sum;
}
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) {
    return 0;
  }
  f(trap);
  return trap.price;
}
