import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spaceCount(text: string): PositiveOrZeroNumber {
  const parts = text.split(" ").length;
  return parts > 0 ? parts - 1 : 0;
}
