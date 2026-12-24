import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function zeros(value: number): PositiveOrZeroNumber {
  return Math.clz32(value);
}
export function product(): PositiveOrZeroNumber {
  return Math.imul(2, 3);
}
