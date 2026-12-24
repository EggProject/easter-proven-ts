import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function letters(): PositiveOrZeroNumber {
  const letters = [..."tea"];
  return letters.length - 3;
}
