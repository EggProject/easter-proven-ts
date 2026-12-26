import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function orZero(
  value: PositiveOrZeroNumber | undefined,
): PositiveOrZeroNumber {
  let result = value;
  result ??= 0;
  return result;
}
