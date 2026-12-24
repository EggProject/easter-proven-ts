import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function joinedLength(): PositiveOrZeroNumber {
  const text: string = "\uD83D" + "\uDE00";
  return text.length === 2 ? 1 : -1;
}
