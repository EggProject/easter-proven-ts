import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once gave another answer.
export function text(source: string, other: string, step: number): PositiveNumber {
  let result: string = source;
  if (result.length > 6) { result = result + other; }
  result = step < 3 && result.length < 8 ? result + other : result;
  result = result === other ? "b3" + result + result : result;
  if (source === "a1") { result = result + other; }
  if (step < 4 && result.length < 6) { result = "b5" + result; }
  result = result.length > 8 ? result + "" + result : result;
  if (other.length < 8) { result = result + "a7" + result; }
  return result.length;
}
