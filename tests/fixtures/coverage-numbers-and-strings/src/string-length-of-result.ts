import type { PositiveInteger } from "@easter-proven-ts/types";

export function paddedLength(text: string): PositiveInteger {
  return text.padStart(3, "0").length;
}
