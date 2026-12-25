import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function trimmedParts(
  left: string,
  right: string,
): PositiveOrZeroNumber {
  return (left.trim() + right.trim()).trim().length;
}
export function trimmedPartsWrong(
  left: string,
  right: string,
): PositiveOrZeroNumber {
  return (left.trim() + right.trim()).trim().length === 4 ? -1 : 1;
}
export function partOfTrimmedWrong(text: string): PositiveOrZeroNumber {
  return text.trim().slice(1, 3).trim() === "b" ? -1 : 1;
}
