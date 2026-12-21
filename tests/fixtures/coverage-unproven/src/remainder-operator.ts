import type { NonNegative } from "@easter-proven-ts/types";

export function remainder(value: NonNegative): NonNegative {
  return value % 10;
}
