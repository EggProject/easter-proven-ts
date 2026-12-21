import type { NonNegative } from "@easter-proven-ts/types";

export function head(values: readonly [NonNegative, ...string[]]): NonNegative {
  return values[0];
}

export function headWrong(values: readonly [NonNegative, ...string[]]): NonNegative {
  return values[0] - 1;
}
