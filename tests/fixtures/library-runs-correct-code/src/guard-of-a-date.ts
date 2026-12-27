import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Product { price: number; made: Date }
function age(made: Date): number { return Date.now() - made.getTime(); }
export function use(product: Product): PositiveOrZeroNumber {
  if (!Number.isFinite(product.price) || product.price < 0) { return 0; }
  age(product.made);
  return product.price;
}
