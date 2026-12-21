import type { NonNegative } from "@easter-proven-ts/types";

export function orZero(value: NonNegative | undefined): NonNegative {
  let result = value;
  result ??= 0;
  return result;
}
