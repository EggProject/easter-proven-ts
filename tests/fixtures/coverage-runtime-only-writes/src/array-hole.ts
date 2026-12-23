import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function withHole(): PositiveOrZeroNumber[] {
  const values: PositiveOrZeroNumber[] = [1];
  values[2] = 1;
  return values;
}
