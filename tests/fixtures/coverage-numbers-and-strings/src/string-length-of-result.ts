import type { PositiveInt } from "@easter-proven-ts/types";

export function paddedLength(text: string): PositiveInt {
  return text.padStart(3, "0").length;
}
