import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
function inner(items: Box[], names: Map<string, number>): unknown { return [1].concat(...(items as never[])); }
class Loud { price: number = 5; get [Symbol.isConcatSpreadable](): boolean { void this.price; return false; } }
export function use(product: Box, items: Box[], names: Map<string, number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  inner(items, names);
  return product.price - 5;
}
const loud = new Loud();
export const run = (): unknown => use(loud, [loud, loud], new Map<string, number>());
