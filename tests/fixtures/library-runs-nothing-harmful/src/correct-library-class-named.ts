import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class Loud extends Map<string, number> { constructor() { super(); void shared.price; } }
function run(): void { new Map(); }
export function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run();
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared); }
