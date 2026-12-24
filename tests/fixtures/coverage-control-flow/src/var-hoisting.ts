import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function hoisted(isKnown: boolean): PositiveOrZeroNumber {
  if (isKnown) {
    var count: number | undefined = 1;
  }
  return count === undefined ? 0 : count;
}
export function hoistedWrong(isKnown: boolean): PositiveOrZeroNumber {
  if (isKnown) {
    var count: number | undefined = 1;
  }
  return count === undefined ? -1 : count;
}
