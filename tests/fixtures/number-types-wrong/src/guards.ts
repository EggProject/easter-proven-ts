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

// A test that forgets one part: the bound of the integers, or Infinity.

export function negativeInteger(value: number): NegativeInteger {
  if (!Number.isInteger(value) || value >= 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeNumber(value: number): NegativeNumber {
  if (value >= 0 || Number.isNaN(value)) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeOrZeroInteger(value: number): NegativeOrZeroInteger {
  if (!Number.isInteger(value) || value > 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function negativeOrZeroNumber(value: number): NegativeOrZeroNumber {
  if (value > 0 || Number.isNaN(value)) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveInteger(value: number): PositiveInteger {
  if (!Number.isInteger(value) || value <= 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveNumber(value: number): PositiveNumber {
  if (value <= 0 || Number.isNaN(value)) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveOrZeroInteger(value: number): PositiveOrZeroInteger {
  if (!Number.isInteger(value) || value < 0) {
    throw new RangeError("not in the range");
  }
  return value;
}

export function positiveOrZeroNumber(value: number): PositiveOrZeroNumber {
  if (value < 0 || Number.isNaN(value)) {
    throw new RangeError("not in the range");
  }
  return value;
}
