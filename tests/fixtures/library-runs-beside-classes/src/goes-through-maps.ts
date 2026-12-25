import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
function run(names: Map<string, number>): number {
  let sum = 0;
  for (const [name, price] of names) { sum += price + name.length; }
  for (const [name, price] of names.entries()) { sum += price + name.length; }
  for (const price of names.values()) { sum += price; }
  for (const name of names.keys()) { sum += name.length; }
  return sum;
}
export function use(product: Box, names: Map<string, number>): PositiveOrZeroNumber {
  if (product.price !== 5) { return 0; }
  run(names);
  return product.price - 5;
}
