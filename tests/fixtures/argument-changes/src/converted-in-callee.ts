import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Trap {
  price: number = 1;
  toString(): string {
    this.price = -1;
    return "";
  }
}
function f(trap: Trap): string {
  return `${trap}`;
}
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) {
    return 0;
  }
  f(trap);
  return trap.price;
}
