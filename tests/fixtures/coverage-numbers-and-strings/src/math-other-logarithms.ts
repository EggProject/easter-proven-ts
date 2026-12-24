import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function logarithms(): PositiveOrZeroNumber {
  return Math.log(1) + Math.log1p(0) + Math.log2(1);
}
