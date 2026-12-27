import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(price: number, names: Map<string, number>): number {
  const known = new Set<number>();
  known.add(price);
  const byPrice = new Map<number, Box>();
  byPrice.set(price, { price: 1 });
  return known.size + (byPrice.get(1)?.price ?? 0) + (names.has("a") ? 1 : 0) + (names.get("a") ?? 0);
}
export function use(product: Box, price: number, names: Map<string, number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(price, names);
  return product.price - 5;
}
