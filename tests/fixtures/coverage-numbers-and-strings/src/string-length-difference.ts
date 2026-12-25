import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function whiteSpaceCount(text: string): PositiveOrZeroInteger {
  return text.length - text.trim().length;
}

export function whiteSpaceCountWrong(text: string): PositiveOrZeroInteger {
  return text.trim().length - text.length;
}
