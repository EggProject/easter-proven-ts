import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(text: string): PositiveOrZeroNumber {
  let count = 0;
  for (const character of text) {
    count = character === "" ? -1 : 1;
  }
  return count;
}
