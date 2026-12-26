import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once took the counterexample away.
export function text(s: string, y: number): PositiveNumber {
  let t: string = s;
  if (y > 1) { t = "b1" + t + t; }
  if (y > 2) { t = "b2" + t + t; }
  if (y > 3) { t = "b3" + t + t; }
  if (y > 4) { t = "b4" + t + t; }
  if (y > 5) { t = "b5" + t + t; }
  if (y > 6) { t = "b6" + t + t; }
  if (y > 7) { t = "b7" + t + t; }
  return t.length;
}
