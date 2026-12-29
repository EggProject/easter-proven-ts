import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
function pick(value: PositiveOrZeroNumber): number { return value > 5 ? 1 : 0; }
export function wrongArgument(steps: readonly (() => void)[]): void { steps[pick(-1)]!(); }
export function wrongReturn(steps: readonly (() => void)[]): PositiveInteger {
  let index: number = 1;
  steps[(index = -1) + 1]!();
  return index;
}
