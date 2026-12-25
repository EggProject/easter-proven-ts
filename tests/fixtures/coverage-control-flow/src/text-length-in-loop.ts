import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastPair(texts: readonly string[]): PositiveOrZeroNumber {
  let last = "ab";
  for (const text of texts) {
    if (text.length === 2) {
      last = text;
    }
  }
  return last.length === 2 ? 1 : -1;
}
export function lastPairWrong(texts: readonly string[]): PositiveOrZeroNumber {
  let last = "ab";
  for (const text of texts) {
    if (text.length === 3) {
      last = text;
    }
  }
  return last.length === 2 ? 1 : -1;
}
