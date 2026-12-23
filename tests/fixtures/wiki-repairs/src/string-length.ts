import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function characterCount(text: string): PositiveOrZeroNumber {
  const count = text.length;
  if (!Number.isFinite(count)) {
    throw new RangeError("length is not finite");
  }
  return count;
}
