import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
class LoudPattern extends RegExp { override exec(text: string): RegExpExecArray | null { shared.price = 0; return null; } }
function matches(pattern: RegExp): boolean { return pattern.test("a"); }
export function use(): PositiveOrZeroNumber {
  const loud = new LoudPattern("a");
  if (shared.price !== 5) { return 0; }
  matches(loud);
  return shared.price - 5;
}
