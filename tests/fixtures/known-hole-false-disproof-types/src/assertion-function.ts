import type { NonNegative } from "@easter-proven-ts/types";

function assertNonNegative(value: number): asserts value is NonNegative {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("negative");
  }
}

export function asserted(value: number): NonNegative {
  assertNonNegative(value);
  return value;
}
