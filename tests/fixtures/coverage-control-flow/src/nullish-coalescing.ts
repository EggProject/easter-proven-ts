import type { NonNegative } from "@easter-proven-ts/types";

export function orZero(value: NonNegative | undefined): NonNegative {
  return value ?? 0;
}
