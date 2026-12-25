import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function either(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) | 1;
}
export function different(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) ^ 1;
}
export function inverted(): PositiveOrZeroNumber {
  return ~-1;
}

export function eitherWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value | 1;
}

export function differentWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) ^ -1;
}

export function invertedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return ~Math.min(value, 100);
}
