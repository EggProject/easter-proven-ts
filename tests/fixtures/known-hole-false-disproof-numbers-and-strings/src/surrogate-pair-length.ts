import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function joinedLength(): PositiveOrZeroNumber {
  const text: string = "\uD83D" + "\uDE00";
  return text.length === 2 ? 1 : -1;
}

export function characterLength(): PositiveOrZeroNumber {
  return "\u{1F600}".length - 2;
}

export function halfLength(): PositiveOrZeroNumber {
  return "\uD83D".length === 1 ? 1 : -1;
}
