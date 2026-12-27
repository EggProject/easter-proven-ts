import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
function reset(this: Box): void { this.price = 0; }
function run(box: Box): void { [1].forEach(reset, box); }
export function use(): PositiveOrZeroNumber {
  const box: Box = { price: 5 };
  run(box);
  return box.price - 5;
}
