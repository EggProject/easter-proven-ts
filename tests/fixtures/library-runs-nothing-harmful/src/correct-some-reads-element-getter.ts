import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { void shared.price; return 1; }
const loud: number[] = [1]; Object.defineProperty(loud, 0, { get(): number { return spoil(); } });
export function use(): PositiveOrZeroNumber { return wrong(shared, loud); }
function run(list: number[]): void { list.some((one: number): boolean => one > 1); }
function wrong(product: Box, list: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(list);
  return product.price - 5;
}
