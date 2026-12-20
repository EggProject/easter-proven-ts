import type { NonNegative } from "@ts-contracts/types";
import { scale } from "../vendor/fake-math";

// Guarded: proved even though scale() is not analysed.
export function guarded(x: NonNegative): NonNegative {
  const y = scale(x);
  return y >= 0 && y < Infinity ? y : 0;
}

// Unguarded: the result of an unanalysed call cannot be proven.
export function unguarded(x: NonNegative): NonNegative {
  return scale(x);
}
