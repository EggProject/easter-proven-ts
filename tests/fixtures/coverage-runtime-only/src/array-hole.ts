import type { NonNegative } from "@easter-proven-ts/types";

export function withHole(): NonNegative[] {
  const values: NonNegative[] = [1];
  values[2] = 1;
  return values;
}
