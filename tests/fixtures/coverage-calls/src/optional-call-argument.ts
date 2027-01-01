import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function raised(reader?: (value: number) => number): PositiveOrZeroNumber {
  let count: number = 0;
  reader?.((count = 1));
  return count;
}
export function last(reader?: (value: number) => number): PositiveOrZeroNumber {
  let count: number = -1;
  reader?.((count = 1));
  return count;
}
