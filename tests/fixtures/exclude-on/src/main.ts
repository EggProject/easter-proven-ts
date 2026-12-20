import type { NonNegative } from "@easter-proven-ts/types";
import { scale } from "../vendor/fake-math";

// Guarded: proved even though scale() is not analysed.
export function guarded(value: NonNegative): NonNegative {
  const scaled = scale(value);
  return scaled >= 0 && scaled < Infinity ? scaled : 0;
}

// Unguarded: the result of an unanalysed call cannot be proven.
export function unguarded(value: NonNegative): NonNegative {
  return scale(value);
}
