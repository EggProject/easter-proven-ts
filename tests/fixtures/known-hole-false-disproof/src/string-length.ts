import type { NonNegative } from "@easter-proven-ts/types";

export function characterCount(text: string): NonNegative {
  return text.length;
}
