import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function countToConstant(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count = 0;
  while (count < 10) {
    count = count + 1;
  }
  return amount;
}

export function countToParameter(limit: PositiveOrZeroInteger): PositiveOrZeroNumber {
  for (let index = 0; index < limit; index++) {}
  return 1;
}

export function countToLength(values: readonly number[]): PositiveOrZeroNumber {
  for (let index = 0; index < values.length; index++) {}
  return 1;
}

export function longCount(): PositiveOrZeroNumber {
  for (let index = 0; index < 9007199254740991; index++) {}
  return 1;
}
