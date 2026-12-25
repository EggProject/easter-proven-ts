import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function root(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.sqrt(value);
}

export function rootWrong(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) ? Math.sqrt(value) : 0;
}
