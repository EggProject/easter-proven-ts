import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstDigitIndex(text: string): PositiveOrZeroNumber {
  return text.search(/\d/u);
}
