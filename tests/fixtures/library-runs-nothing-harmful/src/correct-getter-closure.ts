import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface Made { readonly box: Box; readonly size: number }
function make(): Made {
  const box: Box = { price: 5 };
  return { box, get size(): number { void box.price; return 1; } };
}
function run(made: Made): number { return made.size; }
export function use(): PositiveOrZeroNumber {
  const made = make();
  if (made.box.price !== 5) { return 0; }
  run(made);
  return made.box.price - 5;
}
