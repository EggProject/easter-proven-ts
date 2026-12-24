import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function last(reader?: (value: number) => number): PositiveOrZeroNumber {
  let count: number = -1;
  reader?.((count = 1));
  return count;
}
