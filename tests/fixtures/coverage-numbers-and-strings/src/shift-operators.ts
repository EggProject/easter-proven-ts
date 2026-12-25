import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function unsigned(value: number): PositiveOrZeroNumber {
  return value >>> 0;
}

export function unsignedWrong(value: number): PositiveOrZeroNumber {
  return (value >>> 0) - 1;
}

export function halved(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let rest = value;
  rest >>>= 1;
  return rest;
}
