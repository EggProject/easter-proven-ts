import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function characterCount(text: string): PositiveOrZeroNumber {
  const count = text.length;
  if (!Number.isFinite(count)) {
    throw new RangeError("length is not finite");
  }
  return count;
}

export function size(text: string): PositiveOrZeroInteger {
  const count = text.length;
  if (!Number.isInteger(count) || count > 9007199254740991) {
    throw new RangeError("text too long");
  }
  return count;
}
