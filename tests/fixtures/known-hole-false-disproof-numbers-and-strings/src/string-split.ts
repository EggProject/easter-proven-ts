import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function wordCount(text: string): PositiveOrZeroNumber {
  return text.split(" ").length - 1;
}
