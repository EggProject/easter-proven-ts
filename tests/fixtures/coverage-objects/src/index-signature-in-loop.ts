import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(record: Record<string, number>): PositiveOrZeroNumber {
  let last = 0;
  for (const name in record) {
    last = name.length;
  }
  return last;
}
export function countedWrong(
  record: Record<string, number>,
): PositiveOrZeroNumber {
  let last = 0;
  for (const name in record) {
    last = name.length - 1;
  }
  return last;
}
