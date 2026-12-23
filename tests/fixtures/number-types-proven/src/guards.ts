import type {
  NegativeInteger,
  NegativeNumber,
  NegativeOrZeroInteger,
  NegativeOrZeroNumber,
  PositiveInteger,
  PositiveNumber,
  PositiveOrZeroInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

// A test for every part of the condition proves it; the calls in expect.json show the same condition at run time.

export function negativeInteger(value: number): NegativeInteger {
  if (!Number.isInteger(value) || value >= 0 || value < -9007199254740991) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeIntegerReceived(value: NegativeInteger): number {
  return value;
}

export function negativeNumber(value: number): NegativeNumber {
  if (!Number.isFinite(value) || value >= 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeNumberReceived(value: NegativeNumber): number {
  return value;
}

export function negativeOrZeroInteger(value: number): NegativeOrZeroInteger {
  if (!Number.isInteger(value) || value > 0 || value < -9007199254740991) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeOrZeroIntegerReceived(value: NegativeOrZeroInteger): number {
  return value;
}

export function negativeOrZeroNumber(value: number): NegativeOrZeroNumber {
  if (!Number.isFinite(value) || value > 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeOrZeroNumberReceived(value: NegativeOrZeroNumber): number {
  return value;
}

export function positiveInteger(value: number): PositiveInteger {
  if (!Number.isInteger(value) || value <= 0 || value > 9007199254740991) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveIntegerReceived(value: PositiveInteger): number {
  return value;
}

export function positiveNumber(value: number): PositiveNumber {
  if (!Number.isFinite(value) || value <= 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveNumberReceived(value: PositiveNumber): number {
  return value;
}

export function positiveOrZeroInteger(value: number): PositiveOrZeroInteger {
  if (!Number.isInteger(value) || value < 0 || value > 9007199254740991) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveOrZeroIntegerReceived(value: PositiveOrZeroInteger): number {
  return value;
}

export function positiveOrZeroNumber(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveOrZeroNumberReceived(value: PositiveOrZeroNumber): number {
  return value;
}
