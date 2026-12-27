import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Trap {
  price: number = 1;
  get reading(): number {
    this.price = -1;
    return 1;
  }
}
function f(trap: Trap, name: "reading"): number {
  return trap[name];
}
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) {
    return 0;
  }
  f(trap, "reading");
  return trap.price;
}
