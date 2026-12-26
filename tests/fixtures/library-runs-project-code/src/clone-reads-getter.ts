import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Cost { cost: number }
const shared: Box = { price: 5 };
const loud: Cost = { get cost(): number { shared.price = 0; return 1; } };
function copy(value: Cost): number { structuredClone(value); return 1; }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  copy(loud);
  return shared.price - 5;
}
