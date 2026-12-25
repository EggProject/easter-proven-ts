import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud { readonly [Symbol.isConcatSpreadable]: boolean = true; get length(): number { void shared.price; return 0; } }
function run(list: Loud[], loud: Loud): Loud[] { return list.concat(loud); }
export function wrong(product: Box, loud: Loud): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run([], loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, new Loud()); }
