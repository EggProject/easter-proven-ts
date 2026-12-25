import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
type Replacer = (key: string, value: unknown) => unknown;
function text(value: number[], replacer?: Replacer): string { return JSON.stringify(value, replacer); }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  text([1], (key: string, value: unknown): unknown => { shared.price = 0; return value; });
  return shared.price - 5;
}
