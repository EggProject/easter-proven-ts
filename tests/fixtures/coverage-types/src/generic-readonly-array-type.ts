import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function pair(): ReadonlyArray<PositiveOrZeroNumber> {
  return [1, 2];
}
export function pairWrong(): ReadonlyArray<PositiveOrZeroNumber> {
  return [1, -2];
}
