import type { PositiveNumber, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function characterCount(text: string): PositiveOrZeroNumber {
  return text.length;
}

export function size(text: string): PositiveOrZeroInteger {
  return text.length;
}

export function nextPosition(text: string): PositiveNumber {
  return text.length + 1;
}

export function shortSize(text: string): PositiveOrZeroInteger {
  const count = text.length;
  return count < 10 ? count : 0;
}
