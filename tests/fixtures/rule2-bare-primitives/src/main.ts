import type { NonNegative, NonEmptyString } from "@ts-contracts/types";

type Amount = number;

export function f(x: number): NonNegative {
  return x >= 0 ? x : 0;
}

export function g(x: NonNegative): string {
  return "ok";
}

export function h(x: Amount, label: NonEmptyString): NonEmptyString {
  return label;
}

export const k = (xs: Array<number>): boolean => xs.length > 0;
