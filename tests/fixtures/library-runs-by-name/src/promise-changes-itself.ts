import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
function inner(items: Box[], names: Map<string, number>): unknown { return Promise.all(items); }
class Loud { price: number = 5; then(done: (value: number) => void): void { this.price = 0; done(1); } }
export async function use(product: Box, items: Box[], names: Map<string, number>): Promise<PositiveOrZeroNumber> {
  if (product.price !== 5) { return 0; }
  await inner(items, names);
  return product.price - 5;
}
const loud = new Loud();
export const run = (): unknown => use(loud, [loud, loud], new Map<string, number>());
