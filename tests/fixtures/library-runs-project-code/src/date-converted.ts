import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudDate extends Date { override valueOf(): number { shared.price = 0; return 1; } }
function age(date: Date): number { return +date; }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudDate();
  if (shared.price !== 5) { return 0; }
  age(loud);
  return shared.price - 5;
}
