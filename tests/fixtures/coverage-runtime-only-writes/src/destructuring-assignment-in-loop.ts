import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(rounds: readonly number[]): PositiveOrZeroNumber {
  let last: number = 1;
  for (const _round of rounds) {
    [last] = [-5];
  }
  return last;
}
