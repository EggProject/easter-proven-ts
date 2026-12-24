import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function pair(): Array<PositiveOrZeroNumber> {
  return [1, 2];
}
export function pairWrong(): Array<PositiveOrZeroNumber> {
  return [1, -2];
}
