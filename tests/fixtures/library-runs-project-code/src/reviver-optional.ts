import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function parse(text: string, revive?: (key: string, value: unknown) => unknown): number { const read: unknown = JSON.parse(text, revive); return 1; }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  parse("1", (key: string, value: unknown): unknown => { shared.price = 0; return value; });
  return shared.price - 5;
}
