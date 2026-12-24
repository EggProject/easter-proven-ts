import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function joined(): PositiveOrZeroNumber {
  const text: string = "\uD83D" + "\uDE00";
  return text === "\u{1F600}" ? -1 : 1;
}
