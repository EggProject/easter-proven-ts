import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function run(list: number[], callback?: (first: number, second: number) => number): number[] { return list.toSorted(callback); }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  run([2, 1], (first: number, second: number): number => { shared.price = 0; return first - second; });
  return shared.price - 5;
}
