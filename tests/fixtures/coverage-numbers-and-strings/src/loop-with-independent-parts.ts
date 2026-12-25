import type { NegativeInteger, NonEmptyString, PositiveInteger, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function leftOnce(text: NonEmptyString, count: PositiveInteger): PositiveInteger {
  let left: number = count;
  while (left > 5) {
    left -= 100;
    if (text.length > 0) {
      return 1;
    }
  }
  return left;
}

export function leftOnceWrong(text: string, count: PositiveInteger): PositiveInteger {
  let left: number = count;
  while (left > 5) {
    left -= 100;
    if (text.length > 0) {
      return 1;
    }
  }
  return left;
}

export function countedAndShortened(text: string): PositiveOrZeroInteger {
  let rest = text;
  let steps = 0;
  while (rest.length > 1 && steps < 100) {
    rest = rest.slice(1);
    steps += 1;
  }
  return steps;
}

export function countedAndShortenedWrong(text: string): PositiveInteger {
  let rest = text;
  let steps = 0;
  while (rest.length > 1 && steps < 100) {
    rest = rest.slice(1);
    steps += 1;
  }
  return steps;
}

export function gapAfterLoop(low: NegativeInteger, high: PositiveInteger): PositiveOrZeroNumber {
  let reached: number = low;
  while (reached < high) {
    reached = high;
  }
  return high - reached;
}

export function gapAfterLoopWrong(low: NegativeInteger, high: PositiveInteger): PositiveInteger {
  let reached: number = low;
  while (reached < high) {
    reached = high;
  }
  return high - reached;
}
