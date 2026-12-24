import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return +value;
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  return +value;
}
