import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once gave another answer.
export function text(s: string, p: string, y: number): PositiveNumber {
  let t: string = s;
  if (t.length > 6) { t = t + p; }
  t = y < 3 && t.length < 8 ? t + p : t;
  t = t === p ? "b3" + t + t : t;
  if (s === "a1") { t = t + p; }
  if (y < 4 && t.length < 6) { t = "b5" + t; }
  t = t.length > 8 ? t + "" + t : t;
  if (p.length < 8) { t = t + "a7" + t; }
  return t.length;
}
