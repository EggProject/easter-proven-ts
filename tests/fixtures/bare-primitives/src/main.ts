import type { NonEmptyString, NonNegative } from "@ts-contracts/types";

type Amount = number;

// Bare number and string are allowed in signatures. They carry no condition:
// a bare parameter is an unconstrained value in the proof.
export function clampAmount(x: number): NonNegative {
  return x >= 0 && x < Infinity ? x : 0;
}

export function describe(x: NonNegative): string {
  return "ok";
}

export function pick(x: Amount, label: NonEmptyString): NonEmptyString {
  return label;
}

export const hasItems = (xs: Array<number>): boolean => xs.length > 0;
