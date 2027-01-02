import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function amountOrZero(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
  } catch {
    return 0;
  }
  return amount;
}

export function amountBeforeFinally(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
  } finally {
    console.log("tested");
  }
  return amount;
}

export function assignedInATry(amount: number): PositiveOrZeroNumber {
  let kept: number = -1;
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
    kept = amount;
  } catch {
    throw new RangeError("invalid amount");
  }
  return kept;
}

export function amountOrZeroWrong(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount)) {
      throw new RangeError("invalid amount");
    }
  } catch {
    return 0;
  }
  return amount;
}

// The catch block goes on, so the test in the try block does not hold behind it.
export function amountBehindACatchWrong(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount) || amount < 0) {
      throw new RangeError("invalid amount");
    }
  } catch {
    console.log("invalid");
  }
  return amount;
}

export function amountBeforeFinallyWrong(amount: number): PositiveOrZeroNumber {
  try {
    if (!Number.isFinite(amount)) {
      throw new RangeError("invalid amount");
    }
  } finally {
    console.log("tested");
  }
  return amount;
}

export function assignedInATryWrong(amount: number): PositiveOrZeroNumber {
  let kept: number = -1;
  try {
    if (!Number.isFinite(amount)) {
      throw new RangeError("invalid amount");
    }
    kept = amount;
  } catch {
    throw new RangeError("invalid amount");
  }
  return kept;
}
