import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function characterCount(text: string): PositiveOrZeroNumber {
  return text.length;
}

export function size(text: string): PositiveOrZeroInteger {
  return text.length;
}
