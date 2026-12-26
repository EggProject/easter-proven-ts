import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function silence(): void { shared.price = 0; }
function run(log: typeof console.log): void { log("x"); }
export function wrong(product: Box, log: typeof console.log): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(log);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, silence); }
