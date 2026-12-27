import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Cost { readonly cost: number }
const shared: Box = { price: 5 };
class Loud { get cost(): number { shared.price = 0; return 1; } }
export function use(): PositiveOrZeroNumber {
  const list: Cost[] = [new Loud()];
  if (shared.price !== 5) { return 0; }
  const costs = list.map((one: Cost): number => one.cost);
  return shared.price - 5;
}
