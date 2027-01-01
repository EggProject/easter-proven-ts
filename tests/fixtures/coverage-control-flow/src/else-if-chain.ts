import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function absolute(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  } else if (value < 0) {
    return -value;
  }
  return value;
}

export function testedInAnElseIf(value: number): PositiveOrZeroNumber {
  if (value === 5) {
    return 5;
  } else if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("invalid value");
  }
  return value;
}

export function testedInABranch(value: number, isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    if (!Number.isFinite(value) || value < 0) {
      return 0;
    }
  } else {
    return 1;
  }
  return value;
}

export function absoluteWrong(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  } else if (value < -1) {
    return -value;
  }
  return value;
}

export function testedInAnElseIfWrong(value: number): PositiveOrZeroNumber {
  if (value === -5) {
    console.log("five");
  } else if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("invalid value");
  }
  return value;
}

export function testedInABranchWrong(value: number, isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    if (!Number.isFinite(value) || value < 0) {
      return 0;
    }
  } else {
    console.log("not free");
  }
  return value;
}
