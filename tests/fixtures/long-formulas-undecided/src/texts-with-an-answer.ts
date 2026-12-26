import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once gave another answer.
export function text(s: string, p: string, y: number): PositiveOrZeroNumber {
  let t: string = s;
  if (y > 1) { t = t + "a1" + t; }
  if (p.length < 4) { t = t + "a2"; }
  if (y > 3) { t = t + "xyxyxy" + t; } else { t = t + "e"; }
  if (y > 4) { t = "b4" + t; }
  if (t.length > 5) { t = t + "" + t; }
  if (t.length > 6) { t = "b6" + t; }
  return t === s + "a1" ? -1 : 0;
}
