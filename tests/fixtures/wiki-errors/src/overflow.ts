import type { NonNegative } from "@easter-proven-ts/types";

export function add(left: NonNegative, right: NonNegative): NonNegative {
  return left + right;
}
