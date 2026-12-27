import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudError extends Error { override toString(): string { shared.price = 0; return ""; } }
function text(problem: Error): string { return `failed: ${problem}`; }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudError();
  if (shared.price !== 5) { return 0; }
  text(loud);
  return shared.price - 5;
}
