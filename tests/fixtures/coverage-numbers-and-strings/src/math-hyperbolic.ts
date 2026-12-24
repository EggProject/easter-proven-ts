import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function hyperbolic(): PositiveOrZeroNumber {
  return Math.sinh(0) + Math.cosh(0) + Math.tanh(0) + Math.asinh(0) + Math.acosh(1) + Math.atanh(0);
}
