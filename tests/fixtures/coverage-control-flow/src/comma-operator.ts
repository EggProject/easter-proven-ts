import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let calls = 0;
  return (calls = calls + 1), amount + calls;
}

export function countedWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let calls = 0;
  return (calls = calls + 1), amount - calls;
}
