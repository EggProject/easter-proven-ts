import type { NonNegative } from "@easter-proven-ts/types";

function count(...values: NonNegative[]): NonNegative {
  return values.length;
}

export function countTwo(): NonNegative {
  return count(1, 2);
}

export function countTwoWrong(): NonNegative {
  return count(1, -2);
}
