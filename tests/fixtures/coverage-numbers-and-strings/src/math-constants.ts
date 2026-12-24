import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function constants(): PositiveOrZeroNumber {
  return Math.E + Math.LN10 + Math.LN2 + Math.LOG10E + Math.LOG2E + Math.PI + Math.SQRT1_2 + Math.SQRT2;
}
