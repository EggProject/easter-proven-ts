import type { NonNegative } from "@easter-proven-ts/types";

function apply(change: (value: NonNegative) => NonNegative, value: NonNegative): NonNegative {
  return change(value);
}

export function doubled(value: NonNegative): NonNegative {
  return apply((current: NonNegative): NonNegative => current / 2, value);
}

export function doubledWrong(value: NonNegative): NonNegative {
  return apply((current: NonNegative): NonNegative => current - 1, value);
}
