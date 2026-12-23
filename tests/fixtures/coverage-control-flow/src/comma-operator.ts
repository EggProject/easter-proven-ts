import type { NonNegative } from "@easter-proven-ts/types";

export function counted(amount: NonNegative): NonNegative {
  let calls = 0;
  return (calls = calls + 1), amount + calls;
}

export function countedWrong(amount: NonNegative): NonNegative {
  let calls = 0;
  return (calls = calls + 1), amount - calls;
}
