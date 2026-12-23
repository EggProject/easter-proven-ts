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

// A value of a narrower type is a value of every wider one.

export function negativeIntegerAsNegativeNumber(value: NegativeInteger): NegativeNumber {
  return value;
}

export function negativeIntegerAsNegativeOrZeroInteger(value: NegativeInteger): NegativeOrZeroInteger {
  return value;
}

export function negativeIntegerAsNegativeOrZeroNumber(value: NegativeInteger): NegativeOrZeroNumber {
  return value;
}

export function negativeNumberAsNegativeOrZeroNumber(value: NegativeNumber): NegativeOrZeroNumber {
  return value;
}

export function negativeOrZeroIntegerAsNegativeOrZeroNumber(value: NegativeOrZeroInteger): NegativeOrZeroNumber {
  return value;
}

export function positiveIntegerAsPositiveNumber(value: PositiveInteger): PositiveNumber {
  return value;
}

export function positiveIntegerAsPositiveOrZeroInteger(value: PositiveInteger): PositiveOrZeroInteger {
  return value;
}

export function positiveIntegerAsPositiveOrZeroNumber(value: PositiveInteger): PositiveOrZeroNumber {
  return value;
}

export function positiveNumberAsPositiveOrZeroNumber(value: PositiveNumber): PositiveOrZeroNumber {
  return value;
}

export function positiveOrZeroIntegerAsPositiveOrZeroNumber(value: PositiveOrZeroInteger): PositiveOrZeroNumber {
  return value;
}
