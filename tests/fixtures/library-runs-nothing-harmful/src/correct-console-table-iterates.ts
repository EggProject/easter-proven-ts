import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { void shared.price; }
class Loud extends Map<any, any> { override [Symbol.iterator](...given: any[]): any { spoil(); return [][Symbol.iterator](); } }
function make(): Map<any, any> { const made = new Loud(); return made; }
type Loudly = ReturnType<typeof make>;
function run(loud: Loudly): void { void console.table(loud); }
export function wrong(product: Box, loud: Loudly): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(loud);
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared, make()); }
