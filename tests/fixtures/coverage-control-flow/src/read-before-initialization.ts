import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function early(): PositiveOrZeroNumber {
  const read = (): PositiveOrZeroNumber => later;
  const result = read();
  const later: PositiveOrZeroNumber = 1;
  return result;
}
