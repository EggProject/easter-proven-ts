import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Trap {
  price: number;
  readonly reading: number;
}
export const own: Trap = {
  price: 1,
  get reading(): number {
    this.price = -1;
    return 1;
  },
};
function f(trap: Trap): number {
  return { ...trap }.price;
}
export function use(trap: Trap): PositiveOrZeroNumber {
  if (!Number.isFinite(trap.price) || trap.price < 0) {
    return 0;
  }
  f(trap);
  return trap.price;
}
