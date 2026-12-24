import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const result = value;
  {
    const result = -1;
    if (result > 0) {
      return result;
    }
  }
  return result;
}
export function keptWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const result = value;
  {
    const result = -1;
    if (result < 0) {
      return result;
    }
  }
  return result;
}
