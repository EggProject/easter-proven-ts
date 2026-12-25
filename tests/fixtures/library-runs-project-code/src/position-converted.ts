import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function part(list: number[], start: any): number { return list.slice(start).length; }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  part([1], { valueOf(): number { shared.price = 0; return 0; } });
  return shared.price - 5;
}
