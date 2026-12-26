import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once gave another answer.
export function text(source: string, other: string, step: number): PositiveOrZeroNumber {
  let result: string = source;
  if (step > 1) { result = result + "a1" + result; }
  if (other.length < 4) { result = result + "a2"; }
  if (step > 3) { result = result + "xyxyxy" + result; } else { result = result + "e"; }
  if (step > 4) { result = "b4" + result; }
  if (result.length > 5) { result = result + "" + result; }
  if (result.length > 6) { result = "b6" + result; }
  return result === source + "a1" ? -1 : 0;
}
