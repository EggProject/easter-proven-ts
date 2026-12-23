import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Amount = number;

// Bare number and string are allowed in signatures. They carry no condition:
// a bare parameter is an unconstrained value in the proof.
export function clampAmount(value: number): PositiveOrZeroNumber {
  return value >= 0 && value < Infinity ? value : 0;
}

export function describe(value: PositiveOrZeroNumber): string {
  return "ok";
}

export function pick(value: Amount, label: NonEmptyString): NonEmptyString {
  return label;
}

export const hasItems = (numbers: Array<number>): boolean => numbers.length > 0;
