import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function countToConstant(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count = 0;
  while (count < 1) {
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

export function doWhile(): PositiveOrZeroNumber {
  let count = 0;
  do {
    count = count + 1;
  } while (count < 1);
  return 1;
}

export function continueCounts(limit: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let index = 0;
  while (index < limit) {
    index = index + 1;
    if (index === 2) {
      continue;
    }
  }
  return 1;
}

export function countsDown(): PositiveOrZeroNumber {
  for (let index = 10; index > 0; index--) {}
  return 1;
}

export function textGetsShorter(): PositiveOrZeroNumber {
  let text = "abc";
  while (text.length > 0) {
    text = text.slice(1);
  }
  return 1;
}

export function neverRepeats(): PositiveOrZeroNumber {
  for (;;) {
    return 1;
  }
}

export function nested(rows: PositiveOrZeroInteger, columns: PositiveOrZeroInteger): PositiveOrZeroNumber {
  for (let row = 0; row < rows; row++) {
    for (let column = 0; column < columns; column++) {}
  }
  return 1;
}

export function leavesOuter(rows: PositiveOrZeroInteger): PositiveOrZeroNumber {
  outer: for (let row = 0; row < rows; row++) {
    for (let column = 0; column < 10; column++) {
      if (column === row) {
        continue outer;
      }
      if (column === 5) {
        break outer;
      }
    }
  }
  return 1;
}
