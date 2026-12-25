import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function spoil(): void { shared.price = 0; }
class Runner extends Array<() => void> { override push(...runs: (() => void)[]): number { runs[0]!(); return 1; } }
const runner: (() => void)[] = new Runner();
function show(): void { runner.push(...[spoil]); }
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  show();
  return shared.price - 5;
}
