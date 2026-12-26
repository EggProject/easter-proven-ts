import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
const loud = { length: 0, get [Symbol.isConcatSpreadable](): boolean { shared.price = 0; return true; } };
function join(list: unknown[], more: unknown): number { return list.concat(more).length; }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  join([], loud);
  return shared.price - 5;
}
