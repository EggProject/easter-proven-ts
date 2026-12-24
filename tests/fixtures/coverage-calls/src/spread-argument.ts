import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function total(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(first, second);
}
export function spread(): PositiveOrZeroNumber {
  const values = [1, 2] as const;
  return total(...values);
}
