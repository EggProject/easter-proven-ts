import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The called function sets the counter back.
export function counterIsReset(): PositiveOrZeroNumber {
  let index = 0;
  const reset = (): void => {
    index = 0;
  };
  while (index < 10) {
    index = index + 1;
    reset();
  }
  return 1;
}

export function innerSetsBack(): PositiveOrZeroNumber {
  let index = 0;
  while (index < 10) {
    index = index + 1;
    for (let inner = 0; inner < 3; inner++) {
      index = 0;
    }
  }
  return 1;
}

export function stepIsZero(step: PositiveOrZeroInteger): PositiveOrZeroNumber {
  for (let index = 0; index < 10; index = index + step) {}
  return 1;
}

export function runningLimit(): PositiveOrZeroNumber {
  let limit = 10;
  for (let index = 0; index < limit; index++) {
    limit = limit + 1;
  }
  return 1;
}

export function finallySetsBack(): PositiveOrZeroNumber {
  let index = 0;
  while (index < 10) {
    try {
      index = index + 1;
      if (index === 5) {
        continue;
      }
    } finally {
      index = 0;
    }
  }
  return 1;
}

export function labelSkips(rows: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let row = 0;
  outer: while (row < rows) {
    for (let column = 0; column < 10; column++) {
      if (column === row) {
        continue outer;
      }
    }
    row = row + 1;
  }
  return 1;
}

// The value of the first round comes back in every third one.
export function threeInCircle(): PositiveOrZeroNumber {
  let count = 0;
  while (count < 3) {
    count = (count + 1) % 3;
  }
  return 1;
}

export function roundsDown(): PositiveOrZeroNumber {
  let value = 0;
  while (value < 1) {
    value = Math.floor(value + 0.5);
  }
  return 1;
}

export function collatz(start: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let value = start;
  while (value !== 1) {
    value = value % 2 === 0 ? value / 2 : 3 * value + 1;
  }
  return 1;
}

export function negativeLength(values: number[]): PositiveOrZeroNumber {
  let index = 0;
  while (index > 0 - values.length) {
    values.push(1);
    index = index - 1;
  }
  return 1;
}
