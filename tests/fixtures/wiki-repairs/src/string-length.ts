import type { PositiveNumber, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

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

export function nextPosition(text: string): PositiveNumber {
  const next = text.length + 1;
  if (!Number.isFinite(next)) {
    throw new RangeError("length is not finite");
  }
  return next;
}

export function shortSize(text: string): PositiveOrZeroInteger {
  const count = text.length;
  return Number.isInteger(count) && count < 10 ? count : 0;
}
