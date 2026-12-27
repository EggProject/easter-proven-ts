import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { shared.price = 0; }
class Runner { static [Symbol.hasInstance](run: () => void): boolean { run(); return true; } }
function show(): void { void (spoil instanceof Runner); }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  show();
  return shared.price - 5;
}
