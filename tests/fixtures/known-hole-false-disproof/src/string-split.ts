import type { NonNegative } from "@easter-proven-ts/types";

export function wordCount(text: string): NonNegative {
  return text.split(" ").length - 1;
}
