import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function made(): PositiveOrZeroNumber {
  return new.target === undefined ? 1 : -1;
}
