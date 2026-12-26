import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once took the counterexample away.
export function text(source: string, step: number): PositiveNumber {
  let result: string = source;
  if (step > 1) { result = "b1" + result + result; }
  if (step > 2) { result = "b2" + result + result; }
  if (step > 3) { result = "b3" + result + result; }
  if (step > 4) { result = "b4" + result + result; }
  if (step > 5) { result = "b5" + result + result; }
  if (step > 6) { result = "b6" + result + result; }
  if (step > 7) { result = "b7" + result + result; }
  return result.length;
}
