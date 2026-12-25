import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function next(): number { void shared.price; return 1; }
class Entry { readonly name: string; constructor(name: string) { this.name = name; } }
class Counted extends Entry { readonly order: number = next(); }
function run(): void { new Counted("a"); }
export function wrong(product: Box): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run();
  return product.price - 5;
}
export function use(): PositiveOrZeroNumber { return wrong(shared); }
