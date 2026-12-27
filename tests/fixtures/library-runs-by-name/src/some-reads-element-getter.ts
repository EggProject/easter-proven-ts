import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): number { shared.price = 0; return 1; }
const loud: number[] = [1]; Object.defineProperty(loud, 0, { get(): number { return spoil(); } });
export function use(): PositiveOrZeroNumber { return wrong(shared, loud); }
function wrong(product: Box, list: number[]): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  list.some((one: number): boolean => one > 1);
  return product.price - 5;
}
