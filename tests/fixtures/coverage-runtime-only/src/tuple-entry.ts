import type { NonNegative } from "@easter-proven-ts/types";

export function width(range: readonly [NonNegative, NonNegative]): number {
  return range[1] - range[0];
}
