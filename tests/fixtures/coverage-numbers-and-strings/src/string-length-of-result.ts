import type { PositiveInteger } from "@easter-proven-ts/types";

export function paddedLength(text: string): PositiveInteger {
  return text.padStart(3, "0").length;
}

export function paddedLengthWrong(text: string): PositiveInteger {
  return text.padStart(3, "0").length - 3;
}

export function paddedWithNothingWrong(text: string): PositiveInteger {
  return text.padStart(3, "").length;
}
