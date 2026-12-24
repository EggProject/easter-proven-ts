import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function made(): PositiveOrZeroNumber[] {
  return Array.of(1, 2);
}
export function empty(): PositiveOrZeroNumber {
  return new Array<number>(3).length;
}
export function tested(): PositiveOrZeroNumber {
  return Array.isArray([]) ? 1 : -1;
}
