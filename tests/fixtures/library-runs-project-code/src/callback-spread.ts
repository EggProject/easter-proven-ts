import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function run(list: number[], ...callbacks: [(value: number) => void]): void { list.forEach(...callbacks); }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  run([1], (value: number): void => { shared.price = 0; });
  return shared.price - 5;
}
