import type { NonNegative } from "@easter-proven-ts/types";

export function low(range: readonly [NonNegative, NonNegative]): NonNegative {
  return range[0];
}

export function lowWrong(range: readonly [NonNegative, NonNegative]): NonNegative {
  return range[0] - 1;
}
