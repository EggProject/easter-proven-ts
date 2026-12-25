import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function logarithms(): PositiveOrZeroNumber {
  return Math.log(1) + Math.log1p(0) + Math.log2(1);
}

export function growth(rate: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.log1p(rate);
}

export function naturalWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.log(value);
}

export function growthWrong(rate: number): PositiveOrZeroNumber {
  return Number.isFinite(rate) ? Math.log1p(rate) : 0;
}

export function bitsWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.log2(value);
}
