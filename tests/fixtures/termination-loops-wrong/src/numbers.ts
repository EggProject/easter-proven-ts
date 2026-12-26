import type { NegativeOrZeroNumber, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// 0.1 added ten times is not 1.
export function floatNeverEqual(): PositiveOrZeroNumber {
  let sum = 0;
  while (sum !== 1) {
    sum = sum + 0.1;
  }
  return 1;
}

// From 2 ** 53 on, a number plus one is the same number.
export function floatStep(limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count = 0;
  while (count < limit) {
    count = count + 1;
  }
  return 1;
}

export function floatStepDown(limit: NegativeOrZeroNumber): PositiveOrZeroNumber {
  let count = 0;
  while (count > limit) {
    count = count - 1;
  }
  return 1;
}

export function bigIntGrows(): PositiveOrZeroNumber {
  let count = 1n;
  while (count > 0n) {
    count = count + 1n;
  }
  return 1;
}

// The smallest number above zero times 0.9 is rounded to itself.
export function shrinksToSmallest(): PositiveOrZeroNumber {
  let value = 1;
  while (value > 0) {
    value = value * 0.9;
  }
  return 1;
}

export function shrinksFromAnywhere(start: number): PositiveOrZeroNumber {
  let value = start;
  while (value > 0) {
    value = value * 0.9;
  }
  return 1;
}

export function infinityStays(start: number): PositiveOrZeroNumber {
  let value = start;
  while (value > 0) {
    value = value * 0.1;
  }
  return 1;
}

export function notANumber(): PositiveOrZeroNumber {
  let sum = NaN;
  while (sum !== 1) {
    sum = sum + 1;
  }
  return 1;
}

// The condition is false after one round, so there is an end. No measure shows it.
export function oppositeZeros(): PositiveOrZeroNumber {
  let value = 0;
  while (1 / value !== -Infinity) {
    value = -value;
  }
  return 1;
}

export function swingsBetweenTwo(): PositiveOrZeroNumber {
  let count = 0;
  while (count < 2) {
    count = 1 - count;
  }
  return 1;
}

export function countsBothWays(limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let low = 0;
  let high = limit;
  while (low < high) {
    low = low + 1;
    high = high + 1;
  }
  return 1;
}

function never(): boolean {
  return false;
}

// It is never reached, and the prover does not know the result of never.
export function behindUnknown(): PositiveOrZeroNumber {
  if (never()) {
    for (;;) {}
  }
  return 1;
}

// A size of 0 never brings the row closer to its limit, whatever the pages are.
export function pagesOfZero(rows: PositiveOrZeroInteger, size: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let pages = 0;
  for (let row = 0; row < rows; row += size) {
    pages += 1;
  }
  return pages;
}

// The pages decide the end, so this is no loop without one.
export function stopsAfterFive(rows: PositiveOrZeroInteger, size: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let pages = 0;
  for (let row = 0; row < rows; row += size) {
    pages += 1;
    if (pages > 5) {
      break;
    }
  }
  return 1;
}
