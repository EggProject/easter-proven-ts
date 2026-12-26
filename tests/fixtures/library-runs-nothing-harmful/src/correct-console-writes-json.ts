import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { void shared.price; }
class Loud { toJSON(...given: any[]): any { spoil(); return 1; } }
function make(): Loud { return new Loud(); }
type Loudly = ReturnType<typeof make>;
function run(loud: Loudly): void { void console.log('%j', loud); }
export function wrong(product: Box, loud: Loudly): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, make()); }
