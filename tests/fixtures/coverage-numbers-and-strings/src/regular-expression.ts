import type { NonNegative } from "@easter-proven-ts/types";

export function firstDigitIndex(text: string): NonNegative {
  return text.search(/\d/u);
}
